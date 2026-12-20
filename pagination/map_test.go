package pagination_test

import (
	"errors"
	"strconv"
	"testing"

	"github.com/maxtanforge/go-frame/pagination"
	"github.com/stretchr/testify/require"
)

func TestMapPage(t *testing.T) {
	p := pagination.Page[int]{Current: 3, Size: 20, Total: 41, Pages: 3, Records: []int{41}}
	convert := func(v int) (string, error) { return strconv.Itoa(v), nil }
	got, err := pagination.Map(p, convert)
	require.NoError(t, err)
	require.Equal(t, pagination.Page[string]{Current: 3, Size: 20, Total: 41, Pages: 3, Records: []string{"41"}}, got)
	p.Current = 4
	p.Records = nil
	got, err = pagination.Map(p, convert)
	require.NoError(t, err)
	require.NotNil(t, got.Records)
	require.EqualValues(t, 41, got.Total)
	_, err = pagination.Map[int, string](p, nil)
	require.ErrorIs(t, err, pagination.ErrNilMapper)
	fail := errors.New("invalid record")
	p.Records = []int{1, 2, 3}
	calls := 0
	got, err = pagination.Map(p, func(v int) (string, error) {
		calls++
		if v == 2 {
			return "", fail
		}
		return convert(v)
	})
	require.ErrorIs(t, err, fail)
	require.Zero(t, got)
	require.Equal(t, 2, calls)
}
