package httperror_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/maxtanforge/go-frame/bizerror"
	"github.com/maxtanforge/go-frame/http/httperror"
	"github.com/stretchr/testify/require"
)

func TestBusinessAllowlist(t *testing.T) {
	a := bizerror.New("a", "公开甲")
	b := bizerror.New("b", "公开乙")
	mapper, err := httperror.NewBusinessMapper(400, a, b)
	require.NoError(t, err)
	cause := fmt.Errorf("private row detail: %w", b)
	got := mapper.MapError(cause)
	var public *httperror.Error
	require.ErrorAs(t, got, &public)
	require.Equal(t, 400, public.Code)
	require.Equal(t, 400, public.Status)
	require.Equal(t, "公开乙", public.Message)
	require.ErrorIs(t, got, cause)
	require.ErrorIs(t, got, b)
	for _, other := range []error{bizerror.New("a", "forged"), errors.New("a"), errors.Join(context.Canceled, a), errors.Join(context.DeadlineExceeded, b), public} {
		require.Same(t, other, mapper.MapError(other))
	}
	for _, targets := range [][]*bizerror.Error{nil, {a, a}, {a, bizerror.New("a", "other")}, {nil}, {bizerror.New("invalid key", "raw")}} {
		_, err = httperror.NewBusinessMapper(400, targets...)
		require.Error(t, err)
		require.NotContains(t, err.Error(), "raw")
	}
	_, err = httperror.NewBusinessMapper(200, a)
	require.Error(t, err)
}
