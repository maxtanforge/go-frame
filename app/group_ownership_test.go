package app_test

import (
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/maxtanforge/go-frame/app"
	"github.com/stretchr/testify/require"
)

func TestIncrementalRegistrationBudget(t *testing.T) {
	const count = 128
	members := make([]app.NamedService, count)
	for i := range members {
		members[i] = app.NamedService{Name: strconv.Itoa(i), Service: new(graphChild)}
	}
	allocs := testing.AllocsPerRun(5, func() {
		g, err := app.NewGroup()
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range members {
			if err := g.Add(m); err != nil {
				t.Fatal(err)
			}
		}
	})
	t.Logf("incremental Add: %.0f allocations for %d services", allocs, count)
	// Leave room for map and slice growth, but reject rebuilding all state per Add.
	require.Less(t, allocs, float64(2*count))
}

type countedChild struct {
	graphChild
	runs atomic.Int32
}

func TestFailedBatchReleasesOnlyNewIndexes(t *testing.T) {
	first := app.NamedService{Name: "first", Service: new(sharedWorker)}
	second := app.NamedService{Name: "second", Service: new(sharedWorker)}
	g, err := app.NewGroup(first)
	require.NoError(t, err)
	require.Error(t, g.Add(second, app.NamedService{Name: "alias", Service: first.Service}))
	require.Error(t, g.Add(second, first))
	require.Error(t, g.Add(first))
	require.NoError(t, g.Add(second))
	require.NoError(t, g.Close())
	require.NoError(t, g.Close())
	for _, m := range []app.NamedService{first, second} {
		require.EqualValues(t, 1, m.Service.(*sharedWorker).closes.Load())
	}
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
