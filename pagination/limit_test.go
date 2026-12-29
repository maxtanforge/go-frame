package pagination_test

import (
	"cmp"
	"context"
	"errors"
	"testing"

	"github.com/maxtanforge/go-frame/pagination"
	"github.com/stretchr/testify/require"
)

func TestWalkLimitProbesWithoutExportingExtraRow(t *testing.T) {
	for _, n := range []int{0, 1, 2, 3, 4, 9} {
		var fetched []int64
		q := pagination.CursorQuery[int, int]{Size: 2, MaxSize: 4, Key: func(row int) int { return row }, Compare: cmp.Compare[int],
			Fetch: func(_ context.Context, after *int, limit int64) ([]int, error) {
				fetched = append(fetched, limit)
				from := 1
				if after != nil {
					from = *after + 1
				}
				var rows []int
				for i := from; i <= n && int64(len(rows)) < limit; i++ {
					rows = append(rows, i)
				}
				return rows, nil
			}}
		var out []int
		result, err := q.WalkLimit(t.Context(), nil, 3, func(_ context.Context, batch []int) error { out = append(out, batch...); return nil })
		require.NoError(t, err)
		require.Len(t, out, min(n, 3))
		require.EqualValues(t, len(out), result.Count)
		require.Equal(t, n > 3, result.Truncated)
		if n > 2 {
			require.Equal(t, []int64{3, 2}, fetched)
		} else {
			require.Equal(t, []int64{3}, fetched)
		}
		require.EqualValues(t, 2, q.Size)
	}
}

func TestWalkLimitFailureAndCancellation(t *testing.T) {
	stop := errors.New("writer")
	calls := 0
	q := pagination.CursorQuery[int, int]{Size: 2, MaxSize: 3, Key: func(v int) int { return v }, Compare: cmp.Compare[int],
		Fetch: func(context.Context, *int, int64) ([]int, error) { calls++; return []int{1, 2}, nil }}
	fail := func(context.Context, []int) error { return stop }
	_, err := q.WalkLimit(t.Context(), nil, 0, fail)
	require.ErrorIs(t, err, pagination.ErrInvalid)
	_, err = q.WalkLimit(t.Context(), nil, 1, nil)
	require.ErrorIs(t, err, pagination.ErrInvalid)
	_, err = q.WalkLimit(t.Context(), nil, 1, fail)
	require.ErrorIs(t, err, stop)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	_, err = q.WalkLimit(ctx, nil, 1, func(context.Context, []int) error { cancel(); return nil })
	require.ErrorIs(t, err, context.Canceled)
	q.Size = 10
	_, err = q.WalkLimit(t.Context(), nil, 1, fail)
	require.ErrorIs(t, err, pagination.ErrInvalid)
	require.Equal(t, 2, calls)
}
