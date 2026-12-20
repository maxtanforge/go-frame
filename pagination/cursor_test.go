package pagination_test

import (
	"cmp"
	"context"
	"errors"
	"testing"

	"github.com/maxtanforge/go-frame/pagination"
	"github.com/stretchr/testify/require"
)

func TestCursorWalk(t *testing.T) {
	calls := 0
	q := pagination.CursorQuery[int, int]{Size: 2, MaxSize: 2, Key: func(v int) int { return v }, Compare: cmp.Compare[int],
		Fetch: func(_ context.Context, after *int, limit int64) ([]int, error) {
			calls++
			require.EqualValues(t, 3, limit)
			if after == nil {
				return []int{-1, 0, 1}, nil
			}
			if *after == 0 {
				return []int{1, 2}, nil
			}
			return nil, nil
		}}
	page, err := q.Page(t.Context(), nil)
	require.NoError(t, err)
	require.True(t, page.HasMore)
	require.NotNil(t, page.Next)
	require.Zero(t, *page.Next)
	require.Equal(t, []int{-1, 0}, page.Records)
	var all []int
	calls = 0
	err = q.Walk(t.Context(), nil, func(_ context.Context, batch []int) error { all = append(all, batch...); return nil })
	require.NoError(t, err)
	require.Equal(t, []int{-1, 0, 1, 2}, all)
	require.Equal(t, 2, calls)
	end := 2
	page, err = q.Page(t.Context(), &end)
	require.NoError(t, err)
	require.NotNil(t, page.Records)
	require.Nil(t, page.Next)
	calls = 0
	stop := errors.New("stop")
	require.ErrorIs(t, q.Walk(t.Context(), nil, func(context.Context, []int) error { return stop }), stop)
	require.Equal(t, 1, calls)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	require.ErrorIs(t, q.Walk(ctx, nil, func(context.Context, []int) error { cancel(); return nil }), context.Canceled)
	require.Equal(t, 2, calls)
}

func TestCursorGuards(t *testing.T) {
	for _, tc := range []struct {
		rows []int
		want error
	}{
		{[]int{3, 4, 4}, pagination.ErrCursorOrder}, {[]int{2, 3}, pagination.ErrCursorOrder}, {[]int{4, 3}, pagination.ErrCursorOrder}, {[]int{3, 4, 5, 6}, pagination.ErrInvalid},
	} {
		q := pagination.CursorQuery[int, int]{Size: 2, MaxSize: 2, Key: func(v int) int { return v }, Compare: cmp.Compare[int], Fetch: func(context.Context, *int, int64) ([]int, error) { return tc.rows, nil }}
		after := 2
		page, err := q.Page(t.Context(), &after)
		require.ErrorIs(t, err, tc.want)
		require.Zero(t, page)
	}
}
