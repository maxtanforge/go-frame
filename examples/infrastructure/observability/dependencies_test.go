package main

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	cacheredis "github.com/maxtanforge/go-frame/cache/redis"
	"github.com/maxtanforge/go-frame/telemetry/otel"
	driver "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

type exampleRedis struct {
	cacheredis.Client
	value  any
	err    error
	parent trace.SpanContext
}

func (r *exampleRedis) Eval(ctx context.Context, _ string, _ []string, _ ...any) *driver.Cmd {
	r.parent = trace.SpanContextFromContext(ctx)
	return driver.NewCmdResult(r.value, r.err)
}

func TestDependencyLookup(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() {
		mock.ExpectClose()
		require.NoError(t, db.Close())
		require.NoError(t, mock.ExpectationsWereMet())
	})
	rec := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec))
	defer func() { require.NoError(t, tp.Shutdown(t.Context())) }()
	adapter, err := telemetry.New(telemetry.Options{TracerProvider: tp})
	require.NoError(t, err)
	client := &exampleRedis{value: "cached"}
	store, err := cacheredis.New(client, cacheredis.Config{Namespace: "orders"})
	require.NoError(t, err)
	lookup, err := newOrderLookup(adapter, store, db)
	require.NoError(t, err)
	status, err := lookup.status(t.Context(), "42")
	require.NoError(t, err)
	require.Equal(t, "cached", status)
	require.True(t, client.parent.IsValid())

	client.value, client.err = nil, driver.Nil
	mock.ExpectQuery("SELECT status").WithArgs("42").WillReturnRows(sqlmock.NewRows([]string{"status"}).AddRow("active"))
	status, err = lookup.status(t.Context(), "42")
	require.NoError(t, err)
	require.Equal(t, "active", status)

	client.err = errors.New("unavailable")
	_, err = lookup.status(t.Context(), "42")
	require.ErrorIs(t, err, client.err)
	var names []string
	for _, span := range rec.Ended() {
		names = append(names, span.Name())
	}
	require.Equal(t, []string{"redis.orders.read", "redis.orders.read", "sql.orders.status", "redis.orders.read"}, names)
}
