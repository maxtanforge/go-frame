package bootstrap

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	"github.com/DATA-DOG/go-sqlmock"
	auth "github.com/maxtanforge/go-frame/auth/http"
	"github.com/maxtanforge/go-frame/auth/principal"
	entdb "github.com/maxtanforge/go-frame/database/ent"
	"github.com/maxtanforge/go-frame/examples/applications/api/internal/category/domain"
	"github.com/maxtanforge/go-frame/examples/applications/api/internal/category/store"
	"github.com/maxtanforge/go-frame/examples/applications/api/internal/ent"
	"github.com/maxtanforge/go-frame/health"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/id"
	"github.com/maxtanforge/go-frame/telemetry/operation"
	"github.com/maxtanforge/go-frame/telemetry/trace"
	"github.com/stretchr/testify/require"
)

// Exercise the service's actual router, operation recorder and generated Ent
// mutations. Only token verification and the SQL connection are simulated.
func TestCategoryPatchCommitBoundary(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
	require.NoError(t, err)
	t.Cleanup(func() {
		mock.ExpectClose()
		require.NoError(t, db.Close())
		require.NoError(t, mock.ExpectationsWereMet())
	})
	lg := slog.New(slog.DiscardHandler)
	driver, err := entdb.New(db, entdb.Options{Dialect: dialect.Postgres, Logger: lg})
	require.NoError(t, err)
	client := ent.NewClient(ent.Driver(driver))
	t.Cleanup(func() { require.NoError(t, client.Close()) })
	repo, err := store.New(client)
	require.NoError(t, err)
	catalog, err := domain.NewCatalog(repo, func() (domain.ID, error) { return domain.NewID(42) })
	require.NoError(t, err)
	ids, err := id.NewSnowflake(1)
	require.NoError(t, err)
	checker, err := health.New(health.Options{Checks: []health.Check{{Name: "database", Probe: db.PingContext}}})
	require.NoError(t, err)
	var events []operation.Event
	sink := operation.SinkFunc(func(_ context.Context, e operation.Event) error {
		events = append(events, e)
		return nil
	})
	verify := auth.VerifyFunc(func(_ context.Context, token string) (principal.Principal, error) {
		return principal.Principal{ID: token, Issuer: "test"}, nil
	})
	api, err := newRouter(catalog, verify, sink, checker, lg, 5*time.Second, ids)
	require.NoError(t, err)

	patch := func(actor string, status, code int, outcome operation.Outcome) {
		t.Helper()
		before := len(events)
		r := httptest.NewRequest(http.MethodPatch, "/categories/2", strings.NewReader(`{"name":"new","note":null}`))
		r.Header.Set("Content-Type", "application/json")
		if actor != "" {
			r.Header.Set("Authorization", "Bearer "+actor)
		}
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		require.Equal(t, status, w.Code, w.Body.String())
		require.NotContains(t, w.Body.String(), "private")
		var result respond.Envelope
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
		require.Equal(t, code, result.Code)
		require.Equal(t, status == http.StatusOK, result.Success)
		require.NotEmpty(t, result.TraceID)
		require.Equal(t, result.TraceID, w.Header().Get(trace.HeaderTraceID))
		if result.Success {
			require.Equal(t, map[string]any{"id": "2", "name": "new", "note": nil}, result.Data)
		} else {
			require.Nil(t, result.Data)
		}
		require.Len(t, events, before+1)
		event := events[before]
		require.Equal(t, result.TraceID, event.TraceID)
		require.Equal(t, "category.patch", event.Action)
		require.Equal(t, actor, event.ActorID)
		require.Equal(t, status, event.Status)
		require.Equal(t, outcome, event.Outcome)
		require.NoError(t, mock.ExpectationsWereMet())
	}

	row := func(name string, note any) *sqlmock.Rows {
		return sqlmock.NewRows([]string{"id", "parent_id", "owner", "name", "note", "system"}).
			AddRow(2, 1, "alice", name, note, false)
	}
	lock := func() {
		mock.ExpectBegin()
		mock.ExpectQuery("SELECT .*business_categories.*FOR UPDATE").WithArgs(int64(2)).WillReturnRows(row("old", "private"))
	}
	update := func() {
		lock()
		mock.ExpectExec(`UPDATE "business_categories" SET .*"note" = NULL.*WHERE .*id.*`).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectQuery("SELECT .*business_categories.*").WillReturnRows(row("new", nil))
	}

	patch("", 401, 401, operation.Denied)
	lock()
	mock.ExpectRollback()
	patch("bob", 403, 40301, operation.Denied)
	update()
	mock.ExpectCommit().WillReturnError(errors.New("private commit diagnostic"))
	patch("alice", 500, 50001, operation.Failed)

	// A separate request may succeed. A failed commit never exposes its snapshot.
	update()
	mock.ExpectCommit()
	patch("alice", 200, 200, operation.Completed)
	mock.ExpectPing()
	w := httptest.NewRecorder()
	api.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	require.Equal(t, http.StatusOK, w.Code)
	require.Len(t, events, 4, "successful readiness probes stay quiet")
}
