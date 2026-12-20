package app_test

import (
	"sync/atomic"
	"testing"

	"github.com/maxtanforge/go-frame/app"
	"github.com/stretchr/testify/require"
)

type countedChild struct {
	graphChild
	runs atomic.Int32
}

func (c *countedChild) Run() error { c.runs.Add(1); return nil }

func TestRegistrationRejectsDuplicatePointer(t *testing.T) {
	leaf := new(countedChild)
	g, err := app.NewGroup(app.NamedService{Name: "first", Service: leaf})
	require.NoError(t, err)
	err = g.Add(app.NamedService{Name: "second", Service: leaf})
	require.ErrorContains(t, err, "first")
	require.ErrorContains(t, err, "second")
	require.NoError(t, g.Shutdown(t.Context()))
	require.EqualValues(t, 1, leaf.calls.Load())
}

func TestRunRejectsSharedGroupBeforeStartingLeaves(t *testing.T) {
	group := func(ms ...app.NamedService) *app.Group {
		g, err := app.NewGroup(ms...)
		require.NoError(t, err)
		return g
	}
	leaf := new(countedChild)
	shared := group(app.NamedService{Name: "worker", Service: leaf})
	branch := func() *app.Group { return group(app.NamedService{Name: "shared", Service: shared}) }
	root := group(app.NamedService{Name: "left", Service: branch()}, app.NamedService{Name: "right", Service: branch()})
	err := root.Run()
	require.ErrorContains(t, err, "left")
	require.ErrorContains(t, err, "right")
	require.NoError(t, root.Shutdown(t.Context()))
	require.Zero(t, leaf.runs.Load())
	require.EqualValues(t, 1, leaf.calls.Load())
}

type sharedWorker struct {
	countedChild
	closes atomic.Int32
}

func (w *sharedWorker) Close() error { w.closes.Add(1); return nil }
func TestCrossBranchServiceHasOneCleanupOwner(t *testing.T) {
	worker := new(sharedWorker)
	branch := func() *app.Group {
		g, err := app.NewGroup(app.NamedService{Name: "task", Service: worker})
		require.NoError(t, err)
		return g
	}
	g, err := app.NewGroup(app.NamedService{Name: "a", Service: branch()}, app.NamedService{Name: "b", Service: branch()})
	require.NoError(t, err)
	require.Error(t, g.Run())
	require.NoError(t, g.Shutdown(t.Context()))
	require.NoError(t, g.Close())
	require.Zero(t, worker.runs.Load())
	require.EqualValues(t, 1, worker.calls.Load())
	require.EqualValues(t, 1, worker.closes.Load())
}
