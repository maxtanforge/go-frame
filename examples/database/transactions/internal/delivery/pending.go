package delivery

import (
	"context"
	"database/sql"
	"errors"
)

// DeliverPending attempts one bounded batch for a single worker. Failed
// targets remain pending. A receiver must deduplicate even after a timeout.
func DeliverPending(ctx context.Context, db *sql.DB, limit int, send func(context.Context, Key) error) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if db == nil || send == nil || limit < 1 || limit > 200 {
		return 0, errors.New("delivery: invalid batch")
	}
	keys, err := pending(ctx, db, limit)
	if err != nil {
		return 0, err
	}
	confirmed := 0
	var failures []error
	for _, key := range keys {
		if err := ctx.Err(); err != nil {
			failures = append(failures, err)
			break
		}
		if err := Deliver(ctx, db, key, send); err != nil {
			failures = append(failures, err)
			continue
		}
		confirmed++
	}
	return confirmed, errors.Join(failures...)
}

// Release the cursor before calling the receiver, even with a one-connection pool.
func pending(ctx context.Context, db *sql.DB, limit int) (keys []Key, err error) {
	rows, err := db.QueryContext(ctx, "SELECT event_id, target FROM outbox WHERE delivered = 0 ORDER BY event_id, target LIMIT ?", limit)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var key Key
		if err := rows.Scan(&key.EventID, &key.Target); err != nil {
			return nil, err
		}
		keys = append(keys, key)
	}
	return keys, rows.Err()
}
