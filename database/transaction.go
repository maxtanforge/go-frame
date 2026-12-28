package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/maxtanforge/go-frame/database/internal/txcleanup"
	"github.com/maxtanforge/go-frame/internal/errdetail"
	"github.com/maxtanforge/go-frame/internal/isnil"
)

// WithTx commits a successful callback, or rolls back on error, panic, or goroutine exit.
// The callback must not commit or roll back the transaction itself.
func (d *DB) WithTx(ctx context.Context, opts *sql.TxOptions, fn func(*sql.Tx) error) error {
	if isnil.Check(ctx) {
		return errors.New("database: context is required")
	}
	if err := errdetail.ContextError(ctx); err != nil {
		return err
	}
	if d.SQLDB() == nil {
		return errors.New("database: not configured")
	}
	if fn == nil {
		return errors.New("database: transaction callback is required")
	}
	tx, err := d.sqlDB.BeginTx(ctx, opts)
	if err != nil {
		return fmt.Errorf("database: begin transaction: %w", err)
	}
	return txcleanup.Run(ctx, tx, fn, func(op string, err error) error {
		return fmt.Errorf("database: %s: %w", op, err)
	})
}

// WithTxResult returns the result only once the database confirms the commit.
// Return detached values, never the live transaction or rows that depend on it.
// Pass tx explicitly to participating functions; only the owner commits.
func WithTxResult[R any](ctx context.Context, db *DB, opts *sql.TxOptions, fn func(*sql.Tx) (R, error)) (R, error) {
	var zero, result R
	if fn == nil {
		return zero, errors.New("database: transaction callback is required")
	}
	err := db.WithTx(ctx, opts, func(tx *sql.Tx) error {
		var err error
		result, err = fn(tx)
		return err
	})
	if err != nil {
		return zero, err
	}
	return result, nil
}
