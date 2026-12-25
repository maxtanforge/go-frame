package dtofields_test

import (
	"reflect"
	"testing"

	"github.com/maxtanforge/go-frame/internal/dtofields"
	"github.com/maxtanforge/go-frame/optional"
	"github.com/stretchr/testify/require"
)

func TestOptionalFieldLayout(t *testing.T) {
	typ := reflect.TypeFor[optional.Field[string]]()
	require.True(t, dtofields.Optional(typ))
	require.Equal(t, "Present", typ.Field(dtofields.PresentIndex).Name)
	require.Equal(t, "Null", typ.Field(dtofields.NullIndex).Name)
	require.Equal(t, "Value", typ.Field(dtofields.ValueIndex).Name)
}
