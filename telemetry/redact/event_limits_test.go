package redact_test

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/maxtanforge/go-frame/telemetry/logger"
	"github.com/maxtanforge/go-frame/telemetry/operation"
	"github.com/maxtanforge/go-frame/telemetry/redact"
	"github.com/stretchr/testify/require"
)

func TestMaskRespectsEventFieldLimits(t *testing.T) {
	p, err := redact.New(redact.Rule{Path: "actor_id", Prefix: 127})
	require.NoError(t, err)
	e := operation.Event{Action: "test", ActorID: strings.Repeat("x", 128), Outcome: operation.Completed}
	masked, err := p.Event(e).Snapshot()
	require.NoError(t, err)
	require.Equal(t, "***", masked.ActorID)
}

func TestDiagnosticTextAndBinary(t *testing.T) {
	p, err := redact.New(redact.Rule{Path: "secret", Drop: true})
	require.NoError(t, err)
	var b bytes.Buffer
	log := slog.New(p.Wrap(slog.NewJSONHandler(&b, nil)))
	log.Info("event", "error", errors.New("connection stopped"), "secret", errors.New("confidential"), "binary", []byte("data"))
	require.Contains(t, b.String(), "connection stopped")
	require.NotContains(t, b.String(), "confidential")
	require.Contains(t, b.String(), `"binary":"***"`)
	attrs := logger.ErrAttrs(errors.New(strings.Repeat("错", 4096)))
	require.LessOrEqual(t, len(attrs[1].Value.String()), 2048)
}
