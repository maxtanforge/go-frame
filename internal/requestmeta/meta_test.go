package requestmeta

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type delayedDeadline struct {
	context.Context
	at time.Time
}

func (c delayedDeadline) Deadline() (time.Time, bool) { return c.at, true }

func TestTraceLoggerBelongsToSelectedIDAndBase(t *testing.T) {
	ctx := Ensure(t.Context())
	base := slog.New(slog.DiscardHandler)
	bound := base.With("trace_id", "first")
	PublishTraceID(ctx, "first")
	PublishTraceLogger(ctx, base, bound)

	id, got := Trace(ctx, base)
	require.Equal(t, "first", id)
	require.Same(t, bound, got)
	id, got = Trace(ctx, slog.New(slog.DiscardHandler))
	require.Equal(t, "first", id)
	require.Nil(t, got)

	PublishTraceID(ctx, "second")
	id, got = Trace(ctx, base)
	require.Equal(t, "second", id)
	require.Nil(t, got)
}

func TestCompletionUsesHandlerTime(t *testing.T) {
	at := time.Now().Add(-2 * time.Second)
	ctx := Ensure(delayedDeadline{Context: t.Context(), at: at.Add(time.Second)})
	first := Finish(ctx, at)
	require.NoError(t, first.Err)
	require.Equal(t, at, first.At)
	require.Equal(t, first, Finish(ctx, at.Add(3*time.Second)))
}

func TestCompletionKeepsFirstCancellation(t *testing.T) {
	base, cancel := context.WithCancel(t.Context())
	ctx := Ensure(base)
	child, stop := context.WithCancel(ctx)
	stop()
	at := time.Now()
	require.ErrorIs(t, Finish(child, at).Err, context.Canceled)
	cancel()
	require.Equal(t, at, Finish(ctx, at.Add(time.Second)).At)
}
