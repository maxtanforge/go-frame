package redact_test

import (
	"bytes"
	"log/slog"
	"testing"

	"github.com/maxtanforge/go-frame/telemetry/operation"
	"github.com/maxtanforge/go-frame/telemetry/redact"
	"github.com/stretchr/testify/require"
)

func TestProtectEventIsolatesNestedFields(t *testing.T) {
	calls := 0
	p, err := redact.New(redact.Rule{Path: "fields.members.phone", Mask: func(string) string {
		calls++
		return "masked"
	}})
	require.NoError(t, err)
	ctx, event := p.ProtectEvent(t.Context(), operation.Event{
		Fields: map[string]any{"members": []map[string]string{{"phone": "original"}}},
	})
	var buf bytes.Buffer
	log := slog.New(p.Wrap(slog.NewJSONHandler(&buf, nil)))
	log.InfoContext(ctx, "unchanged", "event", event)
	require.Equal(t, 1, calls)
	require.Contains(t, buf.String(), "masked")

	members := event.Fields["members"].([]any)
	members[0].(map[string]any)["phone"] = "replacement"
	buf.Reset()
	log.InfoContext(ctx, "modified", "event", event)
	require.NotContains(t, buf.String(), "replacement")
	require.Contains(t, buf.String(), "masked")
	require.Equal(t, 2, calls)
}
