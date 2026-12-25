// Package orders updates the active order through the caller's transaction.
package orders

import (
	"context"
	"database/sql"
	"errors"
)

// ErrConflict indicates a competing transition or a stale application.
var ErrConflict = errors.New("order is no longer active")

// End accepts only a transaction. Passing a root *sql.DB does not compile.
func End(ctx context.Context, tx *sql.Tx, id string) error {
	result, err := tx.ExecContext(ctx, "UPDATE orders SET active = 0 WHERE id = ? AND active = 1", id)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return ErrConflict
	}
	return nil
}
