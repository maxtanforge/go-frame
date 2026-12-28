package app

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

// A deadline can elapse before the runtime delivers the cancellation.
type delayedStartupContext struct {
	context.Context
	at time.Time
}

func (c delayedStartupContext) Deadline() (time.Time, bool) { return c.at, true }

func TestStartupDeadlineBetweenHooks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := delayedStartupContext{t.Context(), time.Now().Add(time.Second)}
		var calls []string
		svc := &testService{
			run:      func() error { t.Error("ran after deadline"); return nil },
			shutdown: func(context.Context) error { return nil },
		}
		a, err := New(svc, Options{Hooks: []Hook{
			{Name: "a", Start: func(context.Context) error {
				calls = append(calls, "start a")
				time.Sleep(time.Second)
				return nil
			}, Stop: func(ctx context.Context) error {
				calls = append(calls, "stop a")
				return ctx.Err()
			}},
			{Name: "b", Start: func(context.Context) error {
				calls = append(calls, "start b")
				return nil
			}},
		}})
		require.NoError(t, err)
		require.ErrorIs(t, a.Run(ctx), context.DeadlineExceeded)
		require.Equal(t, []string{"start a", "stop a"}, calls)
	})
}
