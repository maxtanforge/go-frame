package main

import (
	"context"

	"github.com/maxtanforge/go-frame/cache"
	"github.com/maxtanforge/go-frame/database"
	"github.com/maxtanforge/go-frame/telemetry/otel"
)

// lookupStatus demonstrates explicit tracing around borrowed dependencies.
// A cache miss may query SQL; a cache failure stays visible to the caller.
func lookupStatus(ctx context.Context, adapter *telemetry.Adapter, store cache.Store, db database.Executor, id string) (string, error) {
	var value []byte
	var hit bool
	err := adapter.TraceDependency(ctx, "cache.orders.read", func(child context.Context) error {
		var err error
		value, hit, err = store.Get(child, "status:"+id)
		return err
	})
	if err != nil {
		return "", err
	}
	if hit {
		return string(value), nil
	}
	var status string
	err = adapter.TraceDependency(ctx, "sql.orders.status", func(child context.Context) error {
		return db.QueryRowContext(child, "SELECT status FROM orders WHERE id = ?", id).Scan(&status)
	})
	return status, err
}
