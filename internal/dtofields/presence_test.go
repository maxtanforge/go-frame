package dtofields_test

import (
	"reflect"
	"testing"

	"github.com/maxtanforge/go-frame/internal/dtofields"
	"github.com/maxtanforge/go-frame/optional"
	"github.com/stretchr/testify/require"
)

func TestFieldPresenceRules(t *testing.T) {
	for _, tc := range []struct {
		rules                          string
		optional, hasDefault, required bool
	}{
		{"required", false, false, true},
		{"required", false, true, false},
		{"required", true, false, false},
		{"omitempty,present", true, false, true},
		{"omitempty,present", false, false, false},
		{"dive,present", true, false, false},
		{"min=1,dive,required", false, false, false},
		{"present,dive,required", true, false, true},
	} {
		require.Equal(t, tc.required, dtofields.Required(tc.rules, tc.optional, tc.hasDefault), tc.rules)
	}
	outer, element := dtofields.SplitRules("oneof=dive test,dive,required,dive,present")
	require.Equal(t, "oneof=dive test", outer)
	require.Equal(t, "required,dive,present", element)
}

func TestOptionalFieldLayout(t *testing.T) {
	typ := reflect.TypeFor[optional.Field[string]]()
	require.True(t, dtofields.Optional(typ))
	require.Equal(t, "Present", typ.Field(dtofields.PresentIndex).Name)
	require.Equal(t, "Null", typ.Field(dtofields.NullIndex).Name)
	require.Equal(t, "Value", typ.Field(dtofields.ValueIndex).Name)
}
