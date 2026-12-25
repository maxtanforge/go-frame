package dtofields_test

import (
	"testing"
	"time"

	"github.com/maxtanforge/go-frame/internal/dtofields"
	"github.com/stretchr/testify/require"
)

func TestInputPolicy(t *testing.T) {
	in, ok := dtofields.ParseInput("time=date,trim,accept=millis,empty=omit,null=reject")
	require.True(t, ok)
	require.Equal(t, dtofields.Input{Layout: time.DateOnly, Trim: true, Accept: "millis", Empty: "omit", Null: "reject"}, in)
	require.Equal(t, "omit", in.EmptyMode(false))
	require.Equal(t, "reject", in.EmptyMode(true))
	for _, raw := range []string{
		"trim,trim", "trim=true", "empty", "empty=omit,empty=reject", "null=keep", "null=reject,null=omit",
		"accept=number,accept=string", "accept=boolean", "time=date,time=date", "time=unknown", "trim,", "other",
	} {
		_, valid := dtofields.ParseInput(raw)
		require.False(t, valid, raw)
	}
}
