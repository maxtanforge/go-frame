package sqllog_test

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/maxtanforge/go-frame/database/sqllog"
	framelog "github.com/maxtanforge/go-frame/telemetry/logger"
	"github.com/stretchr/testify/require"
)

func TestSafeExecutor(t *testing.T) {
	pool, m, err := sqlmock.New()
	require.NoError(t, err)
	defer func() {
		m.ExpectClose()
		require.NoError(t, pool.Close())
		require.NoError(t, m.ExpectationsWereMet())
	}()
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	exec, err := sqllog.New(pool, sqllog.Options{Logger: logger, SlowThreshold: time.Hour})
	require.NoError(t, err)
	cause := errors.New("private-driver-message")
	m.ExpectExec("private-statement").WithArgs("private-parameter").WillReturnError(cause)
	_, err = exec.ExecContext(t.Context(), "private-statement", "private-parameter")
	require.ErrorIs(t, err, cause)
	require.Contains(t, logs.String(), `"operation":"exec"`)
	require.NotContains(t, logs.String(), "private")
	logs.Reset()
	var scoped bytes.Buffer
	requestLogger := slog.New(slog.NewJSONHandler(&scoped, nil)).With("trace_id", "request-42")
	requestCtx := framelog.IntoContext(t.Context(), requestLogger)
	m.ExpectExec("private-statement").WillReturnError(cause)
	_, err = exec.ExecContext(requestCtx, "private-statement")
	require.ErrorIs(t, err, cause)
	require.Empty(t, logs.String())
	require.Contains(t, scoped.String(), `"trace_id":"request-42"`)
	require.NotContains(t, scoped.String(), "private")
	m.ExpectQuery("SELECT").WillReturnError(cause)
	row := exec.QueryRowContext(t.Context(), "SELECT private")
	require.ErrorIs(t, row.Scan(), cause)
	require.Contains(t, logs.String(), `"operation":"query_row"`)
	require.NotContains(t, logs.String(), "private")
	logs.Reset()
	m.ExpectBegin()
	tx, err := pool.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	wrapped, err := sqllog.New(tx, sqllog.Options{Logger: logger, SlowThreshold: time.Millisecond})
	require.NoError(t, err)
	m.ExpectQuery("SELECT").WillDelayFor(10 * time.Millisecond).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
	rows, err := wrapped.QueryContext(t.Context(), "SELECT private")
	require.NoError(t, err)
	require.True(t, rows.Next())
	var id int
	require.NoError(t, rows.Scan(&id))
	require.Equal(t, 7, id)
	require.NoError(t, rows.Close()) //nolint:sqlclosecheck // Assert closure before rolling back the transaction.
	require.NoError(t, rows.Err())
	require.Contains(t, logs.String(), `"level":"WARN"`)
	require.NotContains(t, logs.String(), "private")
	m.ExpectRollback()
	require.NoError(t, tx.Rollback())
	logs.Reset()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = exec.ExecContext(ctx, "private")
	require.ErrorIs(t, err, context.Canceled)
	require.Empty(t, logs.String())
	var missing *sql.DB
	_, err = sqllog.New(missing, sqllog.Options{})
	require.Error(t, err)
	_, err = sqllog.New(pool, sqllog.Options{SlowThreshold: -time.Second})
	require.Error(t, err)
}
