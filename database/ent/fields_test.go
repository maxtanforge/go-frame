package entdb_test

import (
	"testing"

	entdb "github.com/maxtanforge/go-frame/database/ent"
	"github.com/maxtanforge/go-frame/optional"
	"github.com/stretchr/testify/require"
)

func TestTypedFilters(t *testing.T) {
	type predicate func(int) bool
	eq := func(want int) predicate { return func(got int) bool { return got == want } }
	f := entdb.NewFilters(eq(1))
	f.AddIf(false, eq(2))
	entdb.AddValue(f, (*int)(nil), func(int) predicate { t.Fatal("unexpected call"); return nil })
	entdb.AddValue(f, new(0), eq)
	f.AddIf(true, eq(3))
	got, err := f.Values()
	require.NoError(t, err)
	require.Len(t, got, 3)
	require.True(t, got[1](0))
	require.True(t, got[2](3))
	got[0] = nil
	copyOf, err := f.Values()
	require.NoError(t, err)
	require.True(t, copyOf[0](1))
	f.AddIf(true, nil)
	got, err = f.Values()
	require.ErrorIs(t, err, entdb.ErrFilter)
	require.Nil(t, got)
	f = entdb.NewFilters[predicate]()
	entdb.AddValue(f, new(1), (func(int) predicate)(nil))
	_, err = f.Values()
	require.ErrorIs(t, err, entdb.ErrFilter)
}

func TestPatchField(t *testing.T) {
	type builder struct {
		calls int
		value string
	}
	var b builder
	set := func(v string) *builder { b.calls++; b.value = v; return &b }
	clearValue := func() *builder { b.calls++; b.value = "cleared"; return &b }
	require.NoError(t, entdb.ApplyField(optional.Field[string]{}, set, clearValue))
	require.Zero(t, b.calls)
	require.NoError(t, entdb.ApplyField(optional.Field[string]{Present: true}, set, clearValue))
	require.Equal(t, builder{1, ""}, b)
	null := optional.Field[string]{Present: true, Null: true}
	require.NoError(t, entdb.ApplyField(null, set, clearValue))
	require.Equal(t, builder{2, "cleared"}, b)
	require.ErrorIs(t, entdb.ApplyField(null, set, nil), entdb.ErrField)
	require.ErrorIs(t, entdb.ApplyField(optional.Field[string]{Present: true}, nil, clearValue), entdb.ErrField)
	require.ErrorIs(t, entdb.ApplyField(optional.Field[string]{Null: true}, set, clearValue), entdb.ErrField)
	require.Equal(t, 2, b.calls)
}
