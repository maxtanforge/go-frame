package schedule

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

// Without an observer, events go to the configured logger rather than the
// process default, so task failures reach the service's managed log sinks.
func TestEventsUseConfiguredLogger(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var output bytes.Buffer
		cause := errors.New("task failure")
		s, err := New([]Task{{Name: "failure", IntervalMS: 10, Run: func(context.Context) error { return cause }}}, Options{
			Logger: slog.New(slog.NewTextHandler(&output, &slog.HandlerOptions{Level: slog.LevelDebug})),
		})
		require.NoError(t, err)
		done := make(chan error, 1)
		go func() { done <- s.Run() }()
		synctest.Wait()
		time.Sleep(19 * time.Millisecond)
		synctest.Wait()
		require.NoError(t, s.Shutdown(context.Background()))
		require.NoError(t, <-done)
		require.Contains(t, output.String(), "level=ERROR msg=\"scheduled task\"")
		require.Contains(t, output.String(), "task failure")
	})
}
