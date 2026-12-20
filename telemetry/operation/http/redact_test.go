package operationhttp_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/maxtanforge/go-frame/telemetry/operation"
	operationhttp "github.com/maxtanforge/go-frame/telemetry/operation/http"
	"github.com/maxtanforge/go-frame/telemetry/redact"
)

func TestRedactionBeforeSink(t *testing.T) {
	p, err := redact.New(redact.Rule{Path: "fields.contact", Suffix: 2})
	if err != nil {
		t.Fatal(err)
	}
	var got operation.Event
	rec, err := operationhttp.New(operation.SinkFunc(func(_ context.Context, e operation.Event) error { got = e; return nil }), operationhttp.Options{Redaction: p})
	if err != nil {
		t.Fatal(err)
	}
	rec.Middleware(operationhttp.With(operationhttp.Metadata{Action: "export"})(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if err := operationhttp.SetFields(r.Context(), map[string]any{"contact": "hidden42"}); err != nil {
			t.Error(err)
		}
	}))).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/export", nil))
	if got.Fields["contact"] != "***42" {
		t.Fatalf("sink: %+v", got)
	}
}
