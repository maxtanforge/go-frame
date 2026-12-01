package validation

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestScopeBuildsChildIndexOnDemand(t *testing.T) {
	root := NewContext(map[string]FieldState{"A.B.C": {Path: Path{"a", "b", "c"}, Decoded: true}}, 0)
	require.Nil(t, root.children)
	child := root.Scope("A")
	require.True(t, child.Valid("B.C"))
	require.Nil(t, child.children)
	require.True(t, child.Scope("B").Valid("C"))
}

func BenchmarkContextWithoutScope(b *testing.B) {
	states := map[string]FieldState{"A.B.C": {Path: Path{"a", "b", "c"}, Decoded: true}}
	b.ReportAllocs()
	for b.Loop() {
		NewContext(states, 0)
	}
}
