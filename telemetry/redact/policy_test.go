package redact_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"github.com/maxtanforge/go-frame/telemetry/operation"
	"github.com/maxtanforge/go-frame/telemetry/redact"
)

func TestCaptureAndSnapshot(t *testing.T) {
	calls := 0
	p, err := redact.New(redact.Rule{Path: "body.members.phone", Suffix: 2}, redact.Rule{Path: "actor_id", Drop: true}, redact.Rule{Path: "fields.email", Mask: func(string) string { calls++; return "masked" }})
	if err != nil {
		t.Fatal(err)
	}
	event := operation.Event{ActorID: "private", Fields: map[string]any{"email": "private"}, Request: json.RawMessage(`{"body":{"members":[{"phone":"private42","api_key":"private"}]}}`)}
	ctx, safe := p.ProtectEvent(t.Context(), event)
	if safe.ActorID != "" || safe.Fields["email"] != "masked" || event.Fields["email"] != "private" || !strings.Contains(string(safe.Request), "***42") || strings.Contains(string(safe.Request), "private") {
		t.Fatalf("invalid snapshot: %+v", safe)
	}
	var buf bytes.Buffer
	lg := slog.New(p.Wrap(slog.NewJSONHandler(&buf, nil)))
	lg.InfoContext(ctx, "event", "event", safe)
	if calls != 1 {
		t.Fatal("double masking")
	}
	safe.Fields["email"] = "private"
	lg.InfoContext(ctx, "event", "event", safe)
	if calls != 2 || strings.Contains(buf.String(), "private") {
		t.Fatal("modified snapshot bypassed rules")
	}
}
func TestRulesAndCycles(t *testing.T) {
	if _, err := redact.New(redact.Rule{Path: "id", Suffix: 2}, redact.Rule{Path: "x.id", Prefix: 1}); err == nil {
		t.Fatal("overlapping masks")
	}
	p, err := redact.New(redact.Rule{Path: "password", Prefix: 1}, redact.Rule{Path: "card", Suffix: 3}, redact.Rule{Path: "drop", Drop: true})
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]any{"pass-word": "private", "card": "123", "drop": "private"}
	m["self"] = m
	var buf bytes.Buffer
	slog.New(p.Wrap(slog.NewJSONHandler(&buf, nil))).Info("fields", "m", m)
	if !json.Valid(buf.Bytes()) || strings.Contains(buf.String(), "private") || strings.Contains(buf.String(), `"card":"123"`) || strings.Contains(buf.String(), "drop") {
		t.Fatal(buf.String())
	}
}
