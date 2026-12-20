// Package sqllog observes database.Executor calls without recording SQL,
// arguments or driver error text.
package sqllog

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"github.com/maxtanforge/go-frame/database"
	"github.com/maxtanforge/go-frame/database/internal/querylog"
	"github.com/maxtanforge/go-frame/internal/isnil"
)

// Options controls safe logging. A request logger takes precedence over Logger.
type Options struct {
	Logger        *slog.Logger
	SlowThreshold time.Duration // Zero selects 200ms.
}

type executor struct {
	next database.Executor
	log  querylog.Recorder
}

// New borrows a pool or transaction. The caller retains ownership. Logging
// stops when the driver returns, before iteration, Scan or rows.Close.
func New(next database.Executor, o Options) (database.Executor, error) {
	if isnil.Check(next) {
		return nil, errors.New("sqllog: executor is required")
	}
	if o.SlowThreshold < 0 {
		return nil, errors.New("sqllog: negative slow threshold")
	}
	if o.SlowThreshold == 0 {
		o.SlowThreshold = 200 * time.Millisecond
	}
	return &executor{next: next, log: querylog.Recorder{Base: o.Logger, Slow: o.SlowThreshold, Message: "sql database operation"}}, nil
}

func (e *executor) ExecContext(ctx context.Context, stmt string, args ...any) (sql.Result, error) {
	start := time.Now()
	result, err := e.next.ExecContext(ctx, stmt, args...)
	e.log.Record(ctx, "exec", start, err)
	return result, err
}
func (e *executor) QueryContext(ctx context.Context, stmt string, args ...any) (*sql.Rows, error) {
	start := time.Now()
	rows, err := e.next.QueryContext(ctx, stmt, args...)
	e.log.Record(ctx, "query", start, err)
	return rows, err
}
func (e *executor) QueryRowContext(ctx context.Context, stmt string, args ...any) *sql.Row {
	start := time.Now()
	row := e.next.QueryRowContext(ctx, stmt, args...)
	e.log.Record(ctx, "query_row", start, row.Err())
	return row
}
