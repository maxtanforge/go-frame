package sqlitetest_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	entdb "github.com/maxtanforge/go-frame/database/ent"
	generated "github.com/maxtanforge/go-frame/examples/ent/ent"
	"modernc.org/sqlite"
)

// A root client can acquire another connection and commit independently.
// Delete through the wrong client *before* the transaction obtains a write lock.
func TestEntTransactionClientBoundary(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	pool := sql.OpenDB(connector{&sqlite.Driver{}, filepath.Join(t.TempDir(), "ent.db")})
	pool.SetMaxOpenConns(3)
	client := generated.NewClient(generated.Driver(entsql.OpenDB(dialect.SQLite, pool)))
	defer func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	}()
	reader, err := pool.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := reader.Close(); err != nil {
			t.Error(err)
		}
	}()
	for _, statement := range []string{"CREATE TABLE products(id INTEGER PRIMARY KEY)", "INSERT INTO products(id) VALUES (1),(2)"} {
		if _, err := reader.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	failed := errors.New("later module failed")
	err = entdb.WithTx(ctx, client.Tx, func(tx *generated.Tx) error {
		if err := client.Product.DeleteOneID(1).Exec(ctx); err != nil {
			return err
		}
		if err := tx.Client().Product.DeleteOneID(2).Exec(ctx); err != nil {
			return err
		}
		return failed
	})
	if !errors.Is(err, failed) {
		t.Fatalf("expected forced rollback, got %v", err)
	}
	var count, id int
	if err := reader.QueryRowContext(ctx, "SELECT count(*),min(id) FROM products").Scan(&count, &id); err != nil {
		t.Fatal(err)
	}
	if count != 1 || id != 2 {
		t.Fatalf("root delete must persist, transaction delete must roll back: count=%d id=%d", count, id)
	}
}
