package resource_test

import (
	"context"
	"errors"
	"testing"

	"github.com/maxtanforge/go-frame/app"
	"github.com/maxtanforge/go-frame/app/resource"
	"github.com/stretchr/testify/require"
)

func TestAppCancellationDuringOpen(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	closeErr := errors.New("close failed")
	var calls []string
	r, err := resource.New(resource.Options[int]{
		Name: "orders",
		Open: func(context.Context) (int, error) {
			calls = append(calls, "open")
			cancel()
			return 7, nil
		},
		Probe: func(context.Context, int) error {
			calls = append(calls, "probe")
			return nil
		},
		Close: func(stop context.Context, value int) error {
			require.NoError(t, stop.Err())
			require.Equal(t, 7, value)
			calls = append(calls, "close")
			return closeErr
		},
	})
	require.NoError(t, err)
	a, err := app.New(unusedService{t}, app.Options{Hooks: []app.Hook{r.Hook()}})
	require.NoError(t, err)
	err = a.Run(ctx)
	require.ErrorIs(t, err, context.Canceled)
	require.ErrorIs(t, err, closeErr)
	require.ErrorIs(t, r.Hook().Stop(t.Context()), closeErr)
	require.Equal(t, []string{"open", "close"}, calls)
	_, err = r.Value()
	require.Error(t, err)
}

func TestLifecycleOnlyProbeHonorsCanceledContext(t *testing.T) {
	r, err := resource.New(resource.Options[int]{
		Name:  "local",
		Open:  func(context.Context) (int, error) { return 0, nil },
		Close: func(context.Context, int) error { return nil },
	})
	require.NoError(t, err)
	var missing *struct{ context.Context }
	require.Error(t, r.Hook().Start(missing))
	require.NoError(t, r.Hook().Start(t.Context()))
	defer func() { require.NoError(t, r.Hook().Stop(t.Context())) }()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, r.Probe(ctx), context.Canceled)
	require.Error(t, r.Probe(missing))
	require.Error(t, r.Hook().Stop(missing))
	require.NoError(t, r.Probe(t.Context()))
}

func TestProbeCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	probes := 0
	r, err := resource.New(resource.Options[int]{
		Name: "orders",
		Open: func(context.Context) (int, error) { return 7, nil },
		Probe: func(context.Context, int) error {
			probes++
			if probes == 2 {
				cancel()
			}
			return nil
		},
		Close: func(context.Context, int) error { return nil },
	})
	require.NoError(t, err)
	require.NoError(t, r.Hook().Start(t.Context()))
	defer func() { require.NoError(t, r.Hook().Stop(t.Context())) }()
	require.ErrorIs(t, r.Probe(ctx), context.Canceled)
	require.ErrorIs(t, r.Probe(ctx), context.Canceled)
	require.Equal(t, 2, probes)
	require.NoError(t, r.Probe(t.Context()))
}
