// Package txcleanup shares the transaction lifecycle after SQL or Ent begins.
package txcleanup

import (
	"context"
	"database/sql"
	"errors"

	"github.com/maxtanforge/go-frame/internal/errdetail"
)

type transaction interface {
	Commit() error
	Rollback() error
}

// Run owns an open transaction. A failed commit can leave an Ent transaction
// open, so keep cleanup armed until success, including panic and Goexit paths.
// wrap optionally adds driver-specific context to lifecycle errors only.
func Run[T transaction](ctx context.Context, tx T, fn func(T) error, wrap func(string, error) error) (err error) {
	committed := false
	defer func() {
		if committed {
			return
		}
		// A compound error may carry an independent cleanup failure.
		if cause := tx.Rollback(); cause != nil && !errdetail.Only(cause, sql.ErrTxDone) {
			if wrap != nil {
				cause = wrap("rollback", cause)
			}
			err = errors.Join(err, cause)
		}
	}()

	if err = errdetail.ContextError(ctx); err != nil {
		return err
	}
	err = fn(tx)
	if canceled := errdetail.ContextError(ctx); canceled != nil {
		if err == nil {
			return canceled
		}
		if !errors.Is(err, canceled) {
			return errors.Join(err, canceled)
		}
	}
	if err != nil {
		return err
	}
	err = tx.Commit()
	committed = err == nil
	if err != nil && wrap != nil {
		return wrap("commit", err)
	}
	return err
}
