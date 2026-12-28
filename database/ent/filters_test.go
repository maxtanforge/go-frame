package entdb_test

import (
	"strings"
	"testing"
	"time"

	entdb "github.com/maxtanforge/go-frame/database/ent"
	"github.com/stretchr/testify/require"
)

func TestComposedFilters(t *testing.T) {
	or := func(ps ...string) string { return strings.Join(ps, "|") }
	name := func(s string) string { return "name=" + s }
	note := func(s string) string { return "note=" + s }
	q, err := entdb.Keyword(" go ", or, name, note)
	require.NoError(t, err)
	require.Equal(t, []string{"name=go|note=go"}, q)
	q, err = entdb.Keyword(" ", or, name)
	require.NoError(t, err)
	require.Empty(t, q)
	_, err = entdb.Keyword("bad", or, nil)
	require.Error(t, err)
	start, end := time.Unix(1, 0), time.Unix(2, 0)
	gte, lt := func(v time.Time) int64 { return v.Unix() }, func(v time.Time) int64 { return -v.Unix() }
	p, err := entdb.TimeRange(&start, &end, gte, lt)
	require.NoError(t, err)
	require.Equal(t, []int64{1, -2}, p)
	p, err = entdb.TimeRange(nil, &end, gte, lt)
	require.NoError(t, err)
	require.Equal(t, []int64{-2}, p)
	_, err = entdb.TimeRange(&start, &start, gte, lt)
	require.ErrorIs(t, err, entdb.ErrTimeRange)
}
