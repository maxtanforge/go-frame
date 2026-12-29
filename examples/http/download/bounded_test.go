package download

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBoundedStockCSV(t *testing.T) {
	for _, n := range []int{2, 3} {
		var text strings.Builder
		calls := 0
		fetch := func(_ context.Context, after *int64, limit int64) ([]Stock, error) {
			calls++
			require.Nil(t, after)
			require.EqualValues(t, 3, limit)
			return []Stock{{1, 2}, {2, 4}, {3, 6}}[:n], nil
		}
		file, err := StockExport(fetch, 2)
		require.NoError(t, err)
		require.NoError(t, file.Write(t.Context(), &text))
		require.Equal(t, 1, calls)
		require.Equal(t, n > 2, strings.Contains(text.String(), "truncated"))
		require.Contains(t, text.String(), "1,2\n2,4\n")
		require.NotContains(t, text.String(), "3,6")
	}
	stop := errors.New("fetch")
	file, err := StockExport(func(context.Context, *int64, int64) ([]Stock, error) { return nil, stop }, 100)
	require.NoError(t, err)
	var text strings.Builder
	require.ErrorIs(t, file.Write(t.Context(), &text), stop)
	require.Empty(t, text.String())
}
