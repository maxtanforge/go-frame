package ptr_test

import (
	"testing"

	"github.com/maxtanforge/go-frame/ptr"
	"github.com/stretchr/testify/require"
)

func TestNullAndSuppliedZero(t *testing.T) {
	require.Zero(t, ptr.Value[int](nil))
	require.Equal(t, 42, ptr.ValueOr[int](nil, 42))
	require.False(t, ptr.ValueOr(new(false), true))
	require.Equal(t, "", ptr.ValueOr(new(""), "fallback"))
	calls := 0
	label := func(n int) bool { calls++; return n == 0 }
	require.Nil(t, ptr.Map[int](nil, label))
	got := ptr.Map(new(0), label)
	require.NotNil(t, got)
	require.True(t, *got)
	require.Equal(t, 1, calls)
	require.Nil(t, ptr.Map[int, bool](new(1), nil))
}
