package main

import (
	"context"
	"errors"

	cacheredis "github.com/maxtanforge/go-frame/cache/redis"
	"github.com/maxtanforge/go-frame/database"
	"github.com/maxtanforge/go-frame/telemetry/otel"
)

// orderLookup borrows both clients and reuses operation names set at startup.
type orderLookup struct {
	cache              *cacheredis.Cache
	db                 database.Executor
	readCache, readSQL *telemetry.Dependency
}

func newOrderLookup(adapter *telemetry.Adapter, store *cacheredis.Cache, db database.Executor) (*orderLookup, error) {
	if store == nil || db == nil {
		return nil, errors.New("order lookup: cache and database required")
	}
	readCache, err := adapter.NewDependency("redis.orders.read")
	if err != nil {
		return nil, err
	}
	readSQL, err := adapter.NewDependency("sql.orders.status")
	if err != nil {
		return nil, err
	}
	return &orderLookup{cache: store, db: db, readCache: readCache, readSQL: readSQL}, nil
}

// status queries SQL only on a cache miss. Cache failures stay visible.
func (l *orderLookup) status(ctx context.Context, id string) (string, error) {
	var value []byte
	var hit bool
	err := l.readCache.Run(ctx, func(child context.Context) error {
		var err error
		value, hit, err = l.cache.Get(child, "status:"+id)
		return err
	})
	if err != nil {
		return "", err
	}
	if hit {
		return string(value), nil
	}
	var status string
	err = l.readSQL.Run(ctx, func(child context.Context) error {
		return l.db.QueryRowContext(child, "SELECT status FROM orders WHERE id = ?", id).Scan(&status)
	})
	return status, err
}
