package redact_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"github.com/maxtanforge/go-frame/telemetry/operation"
	"github.com/maxtanforge/go-frame/telemetry/redact"
	"github.com/stretchr/testify/require"
)

func TestBoundAndInlineGroupsUseSameRules(t *testing.T) {
	p, err := redact.New(
		redact.Rule{Path: "account.display_name", Prefix: 1, Suffix: 1},
		redact.Rule{Path: "account.internal", Drop: true},
		redact.Rule{Path: "account.token", Prefix: 2},
		redact.Rule{Path: "account.contact.phone", Suffix: 2},
	)
	require.NoError(t, err)
	var buf bytes.Buffer
	log := slog.New(p.Wrap(slog.NewJSONHandler(&buf, nil))).WithGroup("account").
		With("display-name", "张小明", "internal", "private")
	log.Info("entry", "token", "private", slog.Group("contact", "phone", "private42", "active", true))
	var record map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(buf.Bytes(), &record))
	require.JSONEq(t, `{"display-name":"张***明","token":"***","contact":{"phone":"***42","active":true}}`, string(record["account"]))
	buf.Reset()
	log.WithGroup("internal").With("bound", "private").Info("entry", "current", "private")
	require.NotContains(t, buf.String(), "private")
}

func TestMaskFailuresAndRulePrecedence(t *testing.T) {
	for _, mask := range []func(string) string{
		func(s string) string { return s },
		func(string) string { return "" },
		func(string) string { return "bad\nvalue" },
		func(string) string { panic("failed mask") },
	} {
		p, err := redact.New(redact.Rule{Path: "contact", Mask: mask})
		require.NoError(t, err)
		out := p.Event(operation.Event{Fields: map[string]any{"contact": "private"}})
		require.Equal(t, "***", out.Fields["contact"])
	}
	for _, rules := range [][]redact.Rule{
		{{Path: "fields..email"}}, {{Path: "bad key"}}, {{Path: "x", Prefix: -1}},
		{{Path: "x", Drop: true, Suffix: 2}}, {{Path: "user_id", Prefix: 1}, {Path: "user-id", Suffix: 1}},
		make([]redact.Rule, 257),
	} {
		_, err := redact.New(rules...)
		require.Error(t, err)
	}
	p, err := redact.New(
		redact.Rule{Path: "id", Suffix: 2}, redact.Rule{Path: "fields.id"},
		redact.Rule{Path: "note", Drop: true}, redact.Rule{Path: "note", Prefix: 1},
	)
	require.NoError(t, err)
	out := p.Event(operation.Event{Fields: map[string]any{"id": "private42", "note": "private"}})
	require.Equal(t, map[string]any{"id": "***"}, out.Fields)
}

func TestEventRetainsScalarsAndBoundsContainers(t *testing.T) {
	p, err := redact.New()
	require.NoError(t, err)
	out := p.Event(operation.Event{
		Fields: map[string]any{
			"values": []any{true, nil, int8(-1), uint32(2), 3.5},
			"binary": []byte("private"), "indexed": map[int]string{1: "private"},
			"large": make([]string, 4097),
		},
		Request: json.RawMessage(`{"counter":9007199254740993}`),
	})
	require.Equal(t, []any{true, nil, int64(-1), uint64(2), 3.5}, out.Fields["values"])
	for _, name := range []string{"binary", "indexed", "large"} {
		require.Equal(t, "***", out.Fields[name])
	}
	require.Equal(t, `{"counter":9007199254740993}`, string(out.Request))
	for _, raw := range []string{"{", `"` + strings.Repeat("x", 16<<10) + `"`, `"` + strings.Repeat("<", 3000) + `"`} {
		require.Nil(t, p.Event(operation.Event{Request: json.RawMessage(raw)}).Request)
	}
}
