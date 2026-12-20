package validation

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUnknownFieldIsSchemaFailure(t *testing.T) {
	for _, check := range []func(*Context, string) bool{(*Context).Present, (*Context).Null, (*Context).Decoded, (*Context).Invalid, (*Context).Valid} {
		c := NewContext(nil, 0)
		require.False(t, check(c, "MissingName"))
		require.ErrorIs(t, c.Err(), ErrSchema)
	}
}
