package validation_test

import (
	"testing"

	"github.com/maxtanforge/go-frame/validation"
	"github.com/stretchr/testify/require"
)

// A scope exposes exactly the descendants of its prefix, under names relative
// to it, whether they sit in nested structs or below an array element.
func TestScopeContainsOnlyRelativeDescendants(t *testing.T) {
	states := map[string]validation.FieldState{}
	for key, path := range map[string]validation.Path{
		"A":      {"a"},
		"A.B":    {"a", "b"},
		"A.B.C":  {"a", "b", "c"},
		"A[0]":   {"a", 0},
		"A[0].X": {"a", 0, "x"},
		"A[0].Y": {"a", 0, "y"},
		"AB":     {"ab"},
		"AB.C":   {"ab", "c"},
	} {
		states[key] = validation.FieldState{Path: path, Decoded: true}
	}
	root := validation.NewContext(states, 0)

	for prefix, tc := range map[string]struct {
		present, absent []string
	}{
		"A":    {[]string{"B", "B.C", "[0]", "[0].X", "[0].Y"}, []string{"C", "[1]", "AB", "AB.C", "A.B"}},
		"A.B":  {[]string{"C"}, []string{"B", "B.C", "[0].X"}},
		"A[0]": {[]string{"X", "Y"}, []string{"B", "C"}},
	} {
		child := root.Scope(prefix)
		for _, key := range tc.present {
			require.True(t, child.Valid(key), "%s: %s should be in scope", prefix, key)
		}
		for _, key := range tc.absent {
			require.False(t, child.Valid(key), "%s: %s should not be in scope", prefix, key)
		}
	}
}

func TestInvalidDescendantMarksOnlyAncestors(t *testing.T) {
	for _, initial := range []bool{true, false} {
		c := validation.NewContext(map[string]validation.FieldState{
			"Lines":          {Path: validation.Path{"lines"}, Decoded: true},
			"Lines[0]":       {Path: validation.Path{"lines", 0}, Decoded: true},
			"Lines[0].Price": {Path: validation.Path{"lines", 0, "price"}, Decoded: true, Invalid: initial},
			"Lines[1]":       {Path: validation.Path{"lines", 1}, Decoded: true},
		}, 0)
		if !initial {
			require.True(t, c.Valid("Lines"))
			c.Add("Lines[0].Price", "min", "价格必须大于零")
		}
		for _, name := range []string{"Lines", "Lines[0]", "Lines[0].Price"} {
			require.True(t, c.Invalid(name), name)
			require.False(t, c.Valid(name), name)
		}
		require.True(t, c.Valid("Lines[1]"))
	}
}
