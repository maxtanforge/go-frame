package operation_test

import (
	"bytes"
	"context"
	"log/slog"
	"math"
	"strconv"
	"testing"

	"github.com/maxtanforge/go-frame/telemetry/operation"
	"github.com/stretchr/testify/require"
)

func TestEventRejectsInvalidMetadataBeforeLogging(t *testing.T) {
	var logs bytes.Buffer
	sink := operation.NewSlogSink(slog.New(slog.NewJSONHandler(&logs, nil)))
	for _, mutate := range []func(*operation.Event){
		func(e *operation.Event) { e.Action = "" },
		func(e *operation.Event) { e.Description = "invalid\ntext" },
		func(e *operation.Event) { e.Status = 600 },
		func(e *operation.Event) { e.DurationMS = math.NaN() },
		func(e *operation.Event) { e.Outcome = "unknown" },
		func(e *operation.Event) { e.Fields = map[string]any{"bad-key": true} },
		func(e *operation.Event) { e.Fields = map[string]any{"count": math.Inf(1)} },
		func(e *operation.Event) { e.Fields = map[string]any{"count": float32(math.NaN())} },
	} {
		e := operation.Event{Action: "read", Outcome: operation.Completed}
		mutate(&e)
		require.ErrorIs(t, sink.Record(t.Context(), e), operation.ErrInvalid)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, sink.Record(ctx, operation.Event{Action: "read", Outcome: operation.Completed}), context.Canceled)
	require.Empty(t, logs.String())
}

func TestCopyFieldsCountLimit(t *testing.T) {
	fields := map[string]any{}
	for i := range 16 {
		fields["field"+strconv.Itoa(i)] = i
	}
	snapshot, err := operation.CopyFields(fields)
	require.NoError(t, err)
	require.Len(t, snapshot, 16)
	fields["extra"] = true
	snapshot, err = operation.CopyFields(fields)
	require.ErrorIs(t, err, operation.ErrInvalid)
	require.Nil(t, snapshot)
}
