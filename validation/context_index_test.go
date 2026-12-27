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

func TestRecordResolvesAliasesBeforeAndAfterIndexing(t *testing.T) {
	c := NewContext(map[string]FieldState{
		"A": {Path: Path{"items", 0}, Decoded: true},
		"B": {Path: Path{"items", 0}, Decoded: true},
		"C": {Path: Path{"items", 1}, Decoded: true},
	}, 0)
	require.True(t, c.Valid("A"))
	require.Nil(t, c.byPath)
	c.Add("A", "required", "字段必填")
	require.True(t, c.Invalid("B"))
	require.Nil(t, c.byPath)
	require.True(t, c.Valid("C"))
	c.Record(Issue{Path: Path{"items", 1}, Code: "type", Message: "格式不正确"})
	require.True(t, c.Invalid("C"))
	require.NotNil(t, c.byPath)
}

func BenchmarkContextWithoutScope(b *testing.B) {
	states := map[string]FieldState{"A.B.C": {Path: Path{"a", "b", "c"}, Decoded: true}}
	b.ReportAllocs()
	for b.Loop() {
		NewContext(states, 0)
	}
}
