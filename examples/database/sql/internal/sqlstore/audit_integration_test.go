package sqlstore

import (
	"context"
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"
	"github.com/maxtanforge/go-frame/database"
	"github.com/maxtanforge/go-frame/database/audit"
	"github.com/maxtanforge/go-frame/database/mysql"
	"github.com/maxtanforge/go-frame/database/postgres"
	"github.com/maxtanforge/go-frame/examples/database/sql/internal/record"
	"github.com/stretchr/testify/require"
)

func TestAuditHistoryIntegration(t *testing.T) {
	for _, dialect := range []string{"mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			key := "FRAME_TEST_" + strings.ToUpper(dialect) + "_DSN"
			dsn := os.Getenv(key)
			if dsn == "" {
				t.Skip("set " + key + " to opt in")
			}
			var db *database.DB
			var err error
			if dialect == "mysql" {
				cfg, parseErr := mysqlDriver.ParseDSN(dsn)
				require.True(t, parseErr == nil, "invalid MySQL test DSN")
				cfg.ParseTime, cfg.Loc = true, time.UTC
				db, err = mysql.Open(mysql.Options{DSN: cfg.FormatDSN()})
			} else {
				db, err = postgres.Open(postgres.Options{DSN: dsn})
			}
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, db.Close()) })
			for _, shape := range []string{"fresh", "migrated"} {
				t.Run(shape, func(t *testing.T) { exerciseAuditSchema(t, db, dialect, shape) })
			}
		})
	}
}

func exerciseAuditSchema(t *testing.T, db *database.DB, dialect, shape string) {
	t.Helper()
	// Only test-created tables are cleaned up. Include the prefix in index and
	// constraint names as PostgreSQL puts index names in the schema namespace.
	prefix := "ft_" + strings.ToLower(rand.Text()[:12]) + "_"
	qualify := func(q string) string { return strings.ReplaceAll(q, "frame_", prefix) }
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	readScript := func(name string) string {
		data, err := os.ReadFile(filepath.Join("..", "..", "schema", name+".sql"))
		require.NoError(t, err)
		return qualify(string(data))
	}
	exec := func(statement string) {
		_, err := db.SQLDB().ExecContext(ctx, statement)
		require.NoError(t, err)
	}
	create := func(table, statement string) {
		exec(statement)
		t.Cleanup(func() {
			cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
			defer stop()
			_, err := db.SQLDB().ExecContext(cleanup, "DROP TABLE "+prefix+table)
			require.NoError(t, err)
		})
	}
	statements := strings.Split(strings.TrimSuffix(strings.TrimSpace(readScript(dialect)), ";"), ";")
	create("records", statements[0])
	if shape == "fresh" {
		create("record_audit", statements[1])
		for _, statement := range statements[2:] {
			exec(statement)
		}
	} else {
		// Original audit schema, where the record ID was the primary key.
		timestamp, suffix := "TIMESTAMPTZ(3)", ""
		if dialect == "mysql" {
			timestamp, suffix = "DATETIME(3)", " ENGINE=InnoDB"
		}
		create("record_audit", qualify("CREATE TABLE frame_record_audit ("+
			"record_id BIGINT PRIMARY KEY, action VARCHAR(16) NOT NULL, actor_kind VARCHAR(16) NOT NULL,"+
			"actor_id VARCHAR(128) NOT NULL, occurred_at "+timestamp+" NOT NULL,"+
			"FOREIGN KEY (record_id) REFERENCES frame_records(id))"+suffix))
	}
	store, err := New(db, dialect)
	require.NoError(t, err)
	store.find, store.insert = qualify(store.find), qualify(store.insert)
	store.update, store.audit = qualify(store.update), qualify(store.audit)
	svc := record.Service{IDs: testIDGenerator{}, Transactions: store}
	actor := audit.Actor{Kind: audit.System, ID: "test"}
	row, err := svc.Create(ctx, "first", actor)
	require.NoError(t, err)
	if shape == "migrated" {
		script := readScript("migrate_" + dialect + "_audit_events")
		if dialect == "postgres" {
			exec(script) // Includes BEGIN/COMMIT on the same connection.
		} else {
			for _, statement := range strings.Split(strings.TrimSuffix(strings.TrimSpace(script), ";"), ";") {
				exec(statement)
			}
		}
	}
	for _, title := range []string{"second", "third"} {
		_, err := svc.Rename(ctx, row.ID, title, actor)
		require.NoError(t, err)
	}
	var created, updated, distinctIDs int
	err = db.SQLDB().QueryRowContext(ctx, qualify("SELECT COUNT(CASE WHEN action='created' THEN 1 END), "+
		"COUNT(CASE WHEN action='updated' THEN 1 END), COUNT(DISTINCT event_id) FROM frame_record_audit")).Scan(&created, &updated, &distinctIDs)
	require.NoError(t, err)
	require.Equal(t, []int{1, 2, 3}, []int{created, updated, distinctIDs})
}
