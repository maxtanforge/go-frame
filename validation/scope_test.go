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
		"A":    {[]string{"B", "B.C"}, []string{"C", "[0]", "[0].X", "[0].Y", "AB", "AB.C", "A.B"}},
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
