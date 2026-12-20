// Package querylog shares safe operation timing between SQL adapters.
package querylog

import (
	"context"
	"log/slog"
	"time"

	"github.com/maxtanforge/go-frame/internal/errdetail"
	framelog "github.com/maxtanforge/go-frame/telemetry/logger"
)

// Recorder emits only a fixed operation name, duration and outcome.
type Recorder struct {
	Base    *slog.Logger
	Slow    time.Duration
	Message string
}

// Record deliberately receives neither the statement nor its arguments.
func (l Recorder) Record(ctx context.Context, operation string, start time.Time, err error) {
	elapsed := time.Since(start)
	level := slog.LevelWarn
	canceled := onlyCancellation(err)
	if canceled {
		level = slog.LevelDebug
	} else if err != nil {
		level = slog.LevelError
	} else if elapsed < l.Slow {
		return
	}
	logger := framelog.FromContextOr(ctx, l.Base)
	// Query measures execution until rows are returned, not iteration or Scan.
	logger.Log(ctx, level, l.Message, "operation", operation, "duration_ms", float64(elapsed)/float64(time.Millisecond), "failed", err != nil && !canceled, "canceled", canceled)
}

// Joined errors can contain a cancellation and an independent database failure.
// Treat only a single wrapping chain ending at context.Canceled as cancellation.
func onlyCancellation(err error) bool { return errdetail.Only(err, context.Canceled) }
