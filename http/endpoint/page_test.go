package endpoint_test

import (
	"context"
	"errors"
	"testing"

	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/pagination"
	"github.com/stretchr/testify/require"
)

func TestPageAdapter(t *testing.T) {
	in, err := pagination.DefaultPolicy().Bind(3, 10)
	require.NoError(t, err)
	calls := 0
	query := func(ctx context.Context, q string, w pagination.Window) (pagination.Page[int], error) {
		require.Same(t, t.Context(), ctx)
		require.Equal(t, "filter", q)
		require.EqualValues(t, 20, w.Offset())
		calls++
		return pagination.NewPage([]int{1, 2}, w, 42)
	}
	twice := func(n int) int { return n * 2 }
	got, err := endpoint.PageValues(t.Context(), in, "filter", query, twice)
	require.NoError(t, err)
	require.Equal(t, &pagination.Page[int]{Current: 3, Size: 10, Total: 42, Pages: 5, Records: []int{2, 4}}, got)
	stop := errors.New("stop")
	bad, err := endpoint.Page(t.Context(), in, "filter", query, func(v int) (int, error) {
		if v == 2 {
			return 0, stop
		}
		return v, nil
	})
	require.ErrorIs(t, err, stop)
	require.Nil(t, bad)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = endpoint.PageValues(ctx, in, "filter", query, twice)
	require.ErrorIs(t, err, context.Canceled)
	_, err = endpoint.PageValues[string, int, int](t.Context(), in, "filter", query, nil)
	require.ErrorIs(t, err, pagination.ErrNilMapper)
	_, err = endpoint.PageValues(t.Context(), in, "filter", nil, twice)
	require.Error(t, err)
	in.Size++
	_, err = endpoint.PageValues(t.Context(), in, "filter", query, twice)
	require.ErrorIs(t, err, pagination.ErrInvalid)
	require.Equal(t, 2, calls)
}

func TestPageErrorsStopBeforeMapping(t *testing.T) {
	in, err := pagination.DefaultPolicy().Bind(1, 10)
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stop := errors.New("query")
	for _, want := range []error{stop, context.Canceled} {
		got, err := endpoint.PageValues(ctx, in, 1, func(context.Context, int, pagination.Window) (pagination.Page[int], error) {
			if errors.Is(want, context.Canceled) {
				cancel()
				return pagination.Page[int]{Records: []int{1}}, nil
			}
			return pagination.Page[int]{}, stop
		}, func(int) int { t.Fatal("mapping ran"); return 0 })
		require.Nil(t, got)
		require.ErrorIs(t, err, want)
	}
}

func TestPageCancelsBetweenRows(t *testing.T) {
	in, err := pagination.DefaultPolicy().Bind(1, 10)
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls := 0
	got, err := endpoint.PageValues(ctx, in, "", func(_ context.Context, _ string, w pagination.Window) (pagination.Page[int], error) {
		return pagination.NewPage([]int{1, 2}, w, 2)
	}, func(n int) int { calls++; cancel(); return n })
	require.ErrorIs(t, err, context.Canceled)
	require.Nil(t, got)
	require.Equal(t, 1, calls)
}

func TestPageChecksQueryResultBeforeProjection(t *testing.T) {
	in, err := pagination.DefaultPolicy().Bind(2, 2)
	require.NoError(t, err)
	for name, page := range map[string]pagination.Page[int]{
		"wrong current":    {Current: 1, Size: 2, Total: 5, Pages: 3},
		"wrong size":       {Current: 2, Size: 3, Total: 5, Pages: 2},
		"negative total":   {Current: 2, Size: 2, Total: -1},
		"wrong pages":      {Current: 2, Size: 2, Total: 5, Pages: 2},
		"too many records": {Current: 2, Size: 2, Total: 5, Pages: 3, Records: []int{1, 2, 3}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := endpoint.PageValues(t.Context(), in, "", func(context.Context, string, pagination.Window) (pagination.Page[int], error) { return page, nil }, func(v int) int { t.Fatal("unexpected projection"); return v })
			require.ErrorIs(t, err, pagination.ErrInvalid)
			require.Nil(t, got)
		})
	}
}
