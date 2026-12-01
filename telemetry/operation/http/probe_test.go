package operationhttp_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/maxtanforge/go-frame/telemetry/logger"
	"github.com/maxtanforge/go-frame/telemetry/operation"
	operationhttp "github.com/maxtanforge/go-frame/telemetry/operation/http"
	"github.com/stretchr/testify/require"
)

func recording(options operationhttp.Options, events *[]operation.Event) *operationhttp.Recorder {
	rec, err := operationhttp.New(operation.SinkFunc(func(_ context.Context, e operation.Event) error {
		*events = append(*events, e)
		return nil
	}), options)
	if err != nil {
		panic(err)
	}
	return rec
}

// HTTP/2 supplies a body reader even for a request without a body. Nothing was
// left unread, so the event must not claim a body was omitted.
func TestBodylessRequestWithReaderHasNoOmittedBody(t *testing.T) {
	var events []operation.Event
	rec := recording(operationhttp.Options{}, &events)
	req := httptest.NewRequest(http.MethodPost, "/orders", nil)
	req.Body = io.NopCloser(strings.NewReader(""))
	req.ContentLength = 0
	rec.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) })).ServeHTTP(httptest.NewRecorder(), req)
	require.Len(t, events, 1)
	require.NotContains(t, string(events[0].Request), "body_omitted")
}

// Platform probes are routine traffic. Successful ones need no operation
// event; a failing readiness probe still does.
func TestQuietHealthSkipsSuccessfulProbeEvents(t *testing.T) {
	var events []operation.Event
	rec := recording(operationhttp.Options{QuietHealth: true}, &events)
	ok := rec.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) }))
	unavailable := rec.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(503) }))
	ok.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/healthz", nil))
	ok.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/readyz", nil))
	ok.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/orders", nil))
	unavailable.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/readyz", nil))
	require.Len(t, events, 2)
	require.Equal(t, "/orders", events[0].Path)
	require.Equal(t, "/readyz", events[1].Path)
	require.Equal(t, 503, events[1].Status)
}

// An event the recorder cannot represent was never handed to the sink; the
// diagnostic must say so instead of blaming the sink.
func TestRejectedEventReportsRejectionNotSinkFailure(t *testing.T) {
	var logs bytes.Buffer
	lg := slog.New(slog.NewJSONHandler(&logs, nil))
	var events []operation.Event
	rec := recording(operationhttp.Options{}, &events)
	req := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(logger.IntoContext(context.Background(), lg))
	rec.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(600) })).ServeHTTP(httptest.NewRecorder(), req)
	require.Empty(t, events)
	require.Contains(t, logs.String(), "operation event rejected")
	require.NotContains(t, logs.String(), "operation sink failed")
}
