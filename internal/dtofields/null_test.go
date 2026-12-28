package dtofields_test

import (
	"github.com/maxtanforge/go-frame/internal/dtofields"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestNullPresence(t *testing.T) {
	for _, tc := range []struct {
		mode  string
		field dtofields.FieldPresence
		want  bool
	}{
		{"", dtofields.FieldPresence{Nullable: true, Rules: "required", HasDefault: true}, false},
		{"omit", dtofields.FieldPresence{Rules: "required", HasDefault: true}, true},
		{"omit", dtofields.FieldPresence{Rules: "present"}, false},
		{"reject", dtofields.FieldPresence{Nullable: true}, false},
		{"", dtofields.FieldPresence{Optional: true, Nullable: true, Rules: "required"}, true},
		{"", dtofields.FieldPresence{Optional: true, Nullable: true, Rules: "omitempty,present"}, false},
		{"", dtofields.FieldPresence{Nullable: true, Rules: "omitempty,present"}, true},
	} {
		require.Equal(t, tc.want, (dtofields.Input{Null: tc.mode}).AllowsNull(tc.field), "%+v", tc)
	}
}
