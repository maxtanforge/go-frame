package main

import (
	"bytes"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/maxtanforge/go-frame/telemetry/operation"
	"github.com/maxtanforge/go-frame/telemetry/redact"
	"github.com/stretchr/testify/require"
)

func TestPortal(t *testing.T) {
	var logs bytes.Buffer
	p, err := redact.New(redact.Rule{Path: "reference", Suffix: 2})
	if err != nil {
		t.Fatal(err)
	}
	h, hooks, err := portal(slog.New(p.Wrap(slog.NewJSONHandler(&logs, nil))), p)
	if err != nil {
		t.Fatal(err)
	}
	if len(hooks) != 1 || hooks[0].Name != "reports" {
		t.Fatal("missing reports module")
	}
	for _, tc := range []struct {
		method, path string
		status       int
		contains     string
	}{
		{"GET", "/openapi.json", 200, `"openapi":"3.1.1"`}, {"GET", "/", 200, "报表示例"}, {"HEAD", "/", 200, ""}, {"GET", "/missing", 404, "404"}, {"GET", "/api/missing", 404, "traceId"},
		{"GET", "/api/reports/v1/preview", 405, "traceId"}, {"POST", "/api/reports/v1/preview", 200, "12345678901234567890"}, {"GET", "/api/reports/v1/download", 200, "example"},
	} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(`{"reference":12345678901234567890}`))
		req.Header.Set("Content-Type", "application/json")
		h.ServeHTTP(w, req)
		if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.contains) {
			t.Errorf("%s: %d %s", tc.path, w.Code, w.Body.String())
		}
	}
	if s := logs.String(); !strings.Contains(s, "report.preview") || strings.Contains(s, "1234567890") || !strings.Contains(s, "***90") {
		t.Fatalf("unexpected log %s", s)
	}
}

// A custom sink can enrich a report before forwarding it to the same logger.
func TestReportLogAfterEnrichment(t *testing.T) {
	p, err := redact.New(redact.Rule{Path: "fields.reports.reference", Suffix: 2})
	require.NoError(t, err)
	var logs bytes.Buffer
	lg := slog.New(p.Wrap(slog.NewJSONHandler(&logs, nil)))
	ctx, event := p.ProtectEvent(t.Context(), operation.Event{
		Action: "report.preview",
		Fields: map[string]any{"reports": []any{map[string]any{"reference": "original42"}}},
	})
	reports := event.Fields["reports"].([]any)
	reports[0] = map[string]any{"reference": "updated73"}
	lg.InfoContext(ctx, "report ready", "event", event)
	require.Contains(t, logs.String(), "***73")
	require.NotContains(t, logs.String(), "updated73")
}
