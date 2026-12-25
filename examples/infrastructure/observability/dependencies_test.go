package main

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/maxtanforge/go-frame/cache"
	"github.com/maxtanforge/go-frame/telemetry/otel"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
)

type exampleCache struct {
	cache.Store
	hit bool
}

func (c exampleCache) Get(context.Context, string) ([]byte, bool, error) {
	return []byte("cached"), c.hit, nil
}
func TestDependencyLookup(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	adapter, err := telemetry.New(telemetry.Options{TracerProvider: noop.NewTracerProvider()})
	require.NoError(t, err)
	status, err := lookupStatus(t.Context(), adapter, exampleCache{hit: true}, db, "42")
	require.NoError(t, err)
	require.Equal(t, "cached", status)
	mock.ExpectQuery("SELECT status").WithArgs("42").WillReturnRows(sqlmock.NewRows([]string{"status"}).AddRow("active"))
	status, err = lookupStatus(t.Context(), adapter, exampleCache{}, db, "42")
	require.NoError(t, err)
	require.Equal(t, "active", status)
	require.NoError(t, mock.ExpectationsWereMet())
}
