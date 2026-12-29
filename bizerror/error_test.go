package bizerror_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/maxtanforge/go-frame/bizerror"
	"github.com/stretchr/testify/require"
)

func TestSentinel(t *testing.T) {
	target := bizerror.New("team_closed", "团队已关闭")
	require.NoError(t, target.Validate())
	require.Equal(t, "team_closed", target.Code())
	require.Equal(t, "团队已关闭", target.Message())
	require.ErrorIs(t, fmt.Errorf("private: %w", target), target)
	require.False(t, errors.Is(target, bizerror.New(target.Code(), target.Message())))
	for _, e := range []*bizerror.Error{nil, {}, bizerror.New("secret code", "public"), bizerror.New("closed", " "), bizerror.New("closed", "unsafe\ntext")} {
		require.ErrorIs(t, e.Validate(), bizerror.ErrInvalid)
	}
}
