package app

import (
	"context"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

func TestGroupDeadlineRetainsMemberError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		memberErr := fmt.Errorf("flush buffer: %w", context.DeadlineExceeded)
		release := make(chan struct{})
		defer close(release)
		group, err := NewGroup(
			NamedService{Name: "writer", Service: &testService{
				shutdown: func(context.Context) error { return memberErr },
				close:    func() error { return nil },
			}},
			NamedService{Name: "pending", Service: &testService{
				shutdown: func(context.Context) error { <-release; return nil },
			}},
		)
		require.NoError(t, err)
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		err = group.Shutdown(ctx)
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.ErrorIs(t, err, memberErr)
	})
}
