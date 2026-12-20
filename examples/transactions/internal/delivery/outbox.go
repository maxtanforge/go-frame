// Package delivery stores and replays individual notification targets.
package delivery

import (
	"context"
	"database/sql"
	"errors"
)

// Key is also the idempotency key at the receiver. Use a composite primary
// key on (event_id, target) and a non-null delivered flag defaulting to 0.
type Key struct{ EventID, Target string }

// Enqueue borrows the application transaction, never the root pool.
func Enqueue(ctx context.Context, tx *sql.Tx, key Key) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO outbox (event_id, target) VALUES (?, ?)", key.EventID, key.Target)
	return err
}

// Deliver runs outside the business transaction. The receiver must deduplicate
// the key atomically, including a replay after a failed acknowledgement.
func Deliver(ctx context.Context, db *sql.DB, key Key, send func(context.Context, Key) error) error {
	var done bool
	err := db.QueryRowContext(ctx, "SELECT delivered FROM outbox WHERE event_id = ? AND target = ?", key.EventID, key.Target).Scan(&done)
	if err != nil || done {
		return err
	}
	if err = send(ctx, key); err != nil {
		return err
	}
	result, err := db.ExecContext(ctx, "UPDATE outbox SET delivered = 1 WHERE event_id = ? AND target = ?", key.EventID, key.Target)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("delivery status not confirmed")
	}
	return nil
}
