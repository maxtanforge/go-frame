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

func TestMapValues(t *testing.T) {
	page := pagination.Page[int]{Current: 2, Size: 2, Total: 7, Pages: 4, Records: []int{3, 4}}
	got, err := pagination.MapValues(page, strconv.Itoa)
	require.NoError(t, err)
	require.Equal(t, pagination.Page[string]{Current: 2, Size: 2, Total: 7, Pages: 4, Records: []string{"3", "4"}}, got)
	page.Records = nil
	got, err = pagination.MapValues(page, strconv.Itoa)
	require.NoError(t, err)
	require.Equal(t, []string{}, got.Records)
	require.EqualValues(t, 7, got.Total)
	got, err = pagination.MapValues[int, string](page, nil)
	require.ErrorIs(t, err, pagination.ErrNilMapper)
	require.Zero(t, got)
}

func TestMapSliceValues(t *testing.T) {
	input := pagination.Slice[int]{Current: 3, Size: 2, HasMore: true, Records: []int{5, 6}}
	got, err := pagination.MapSliceValues(input, func(v int) int { return v * 2 })
	require.NoError(t, err)
	require.Equal(t, pagination.Slice[int]{Current: 3, Size: 2, HasMore: true, Records: []int{10, 12}}, got)
	got.Records[0] = 0
	require.Equal(t, 5, input.Records[0])
	got, err = pagination.MapSliceValues[int, int](input, nil)
	require.ErrorIs(t, err, pagination.ErrNilMapper)
	require.Zero(t, got)
	empty, err := pagination.MapSliceValues(pagination.Slice[int]{}, strconv.Itoa)
	require.NoError(t, err)
	require.Equal(t, []string{}, empty.Records)
}

func TestPageValidateAllowsSeparateSnapshots(t *testing.T) {
	w, err := pagination.NewWindow(3, 2, pagination.DefaultLimits())
	require.NoError(t, err)
	for _, total := range []int64{0, 1, 4, 5, 1<<63 - 1} {
		p, err := pagination.NewPage([]int{1, 2}, w, total)
		require.NoError(t, err)
		require.NoError(t, p.Validate(w))
		require.ErrorIs(t, p.Validate(pagination.Window{}), pagination.ErrInvalid)
		p.Pages++
		require.ErrorIs(t, p.Validate(w), pagination.ErrInvalid)
	}
}
