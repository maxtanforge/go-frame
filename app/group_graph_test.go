package app_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/maxtanforge/go-frame/app"
	"github.com/stretchr/testify/require"
)

type graphChild struct{ calls atomic.Int32 }

func (*graphChild) Run() error                       { return nil }
func (*graphChild) Close() error                     { return nil }
func (g *graphChild) Shutdown(context.Context) error { g.calls.Add(1); return nil }
func TestConcurrentGraphShutdown(t *testing.T) {
	leaf := new(graphChild)
	shared, e := app.NewGroup(app.NamedService{Name: "leaf", Service: leaf})
	require.NoError(t, e)
	a, e := app.NewGroup(app.NamedService{Name: "shared", Service: shared})
	require.NoError(t, e)
	b, e := app.NewGroup(app.NamedService{Name: "shared", Service: shared}, app.NamedService{Name: "a", Service: a})
	require.NoError(t, e)
	require.NoError(t, a.Add(app.NamedService{Name: "b", Service: b}))
	root, e := app.NewGroup(app.NamedService{Name: "a", Service: a}, app.NamedService{Name: "b", Service: b})
	require.NoError(t, e)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	errs := make(chan error, 3)
	for _, g := range []*app.Group{root, a, b} {
		wg.Go(func() { errs <- g.Shutdown(ctx) })
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	require.EqualValues(t, 1, leaf.calls.Load())
}
