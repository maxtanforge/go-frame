package app_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/maxtanforge/go-frame/app"
	"github.com/stretchr/testify/require"
)

type failedClose struct {
	graphChild
	cause error
}

func (s *failedClose) Close() error { return s.cause }
func TestSharedGroupReportsCloseFailureOnce(t *testing.T) {
	cause := errors.New("shared close error")
	leaf, err := app.NewGroup(app.NamedService{Name: "leaf", Service: &failedClose{cause: cause}})
	require.NoError(t, err)
	for range 8 {
		left, e := app.NewGroup(app.NamedService{Name: "shared", Service: leaf})
		require.NoError(t, e)
		right, e := app.NewGroup(app.NamedService{Name: "shared", Service: leaf})
		require.NoError(t, e)
		leaf, err = app.NewGroup(app.NamedService{Name: "left", Service: left}, app.NamedService{Name: "right", Service: right})
		require.NoError(t, err)
	}
	for range 2 {
		err = leaf.Close()
		require.ErrorIs(t, err, cause)
		require.Equal(t, 1, strings.Count(err.Error(), cause.Error()))
	}
}
