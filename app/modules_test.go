package app_test

import (
	"errors"
	"testing"

	"github.com/maxtanforge/go-frame/app"
	"github.com/stretchr/testify/require"
)

func TestRegisterModules(t *testing.T) {
	var order []string
	feature := app.Module{Hook: app.Hook{Name: "feature", DependsOn: []string{"store"}}, Register: func() error { order = append(order, "feature"); return nil }}
	store := app.Module{Hook: app.Hook{Name: "store"}, Register: func() error { order = append(order, "store"); return nil }}
	_, err := app.RegisterModules(feature)
	require.Error(t, err)
	_, err = app.RegisterModules(store, store)
	require.Error(t, err)
	require.Empty(t, order)
	hooks, err := app.RegisterModules(feature, store)
	require.NoError(t, err)
	require.Equal(t, []string{"store", "feature"}, order)
	require.Equal(t, "store", hooks[0].Name)
	failure := errors.New("invalid route")
	store.Register = func() error { return failure }
	hooks, err = app.RegisterModules(feature, store)
	require.ErrorIs(t, err, failure)
	require.Nil(t, hooks)
	require.Len(t, order, 2)
	store.Register = func() error { panic("failed registration") }
	_, err = app.RegisterModules(store)
	require.Error(t, err)
}

func TestCycleIdentifiesDependencies(t *testing.T) {
	module := func(name, dep string) app.Module {
		return app.Module{Hook: app.Hook{Name: name, DependsOn: []string{dep}}, Register: func() error { return nil }}
	}
	_, err := app.RegisterModules(module("blocked", "db"), module("db", "cache"), module("cache", "db"))
	require.ErrorContains(t, err, "db")
	require.ErrorContains(t, err, "cache")
	require.NotContains(t, err.Error(), "blocked")
}
