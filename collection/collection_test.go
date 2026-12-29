package collection_test

import (
	"testing"

	"github.com/maxtanforge/go-frame/collection"
	"github.com/stretchr/testify/require"
)

type row struct{ ID, Team string }

func TestJoin(t *testing.T) {
	input := []row{{"2", "b"}, {"1", "a"}, {"3", "b"}}
	ids := collection.Map(input, func(v row) string { return v.ID })
	require.Equal(t, []string{"2", "1", "3"}, ids)
	teams := collection.Map(input, func(v row) string { return v.Team })
	require.Equal(t, []string{"b", "a"}, collection.Distinct(teams))
	require.Equal(t, []string{"b", "a", "b"}, teams)
	grouped := collection.GroupBy(input, func(v row) string { return v.Team })
	require.Equal(t, []row{input[0], input[2]}, grouped["b"])
	byID, err := collection.IndexBy(input, func(v row) string { return v.ID })
	require.NoError(t, err)
	require.Equal(t, input[2], byID["3"])
	byID, err = collection.IndexBy(input, func(row) string { return "secret" })
	require.ErrorIs(t, err, collection.ErrDuplicateKey)
	require.NotContains(t, err.Error(), "secret")
	require.Nil(t, byID)
}

func TestEmptyAndMissingSelector(t *testing.T) {
	key := func(r row) string { return r.ID }
	require.NotNil(t, collection.Map(nil, key))
	require.NotNil(t, collection.Distinct([]int(nil)))
	require.NotNil(t, collection.GroupBy(nil, key))
	rows, err := collection.IndexBy(nil, key)
	require.NoError(t, err)
	require.NotNil(t, rows)
	_, err = collection.IndexBy[row, string](nil, nil)
	require.ErrorIs(t, err, collection.ErrNilSelector)
	require.Nil(t, collection.Map[row, string](nil, nil))
	require.Nil(t, collection.GroupBy[row, string](nil, nil))
}
