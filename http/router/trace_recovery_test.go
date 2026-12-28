package router_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/maxtanforge/go-frame/http/middleware"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/telemetry/logger"
	"github.com/maxtanforge/go-frame/telemetry/trace"
	"github.com/stretchr/testify/require"
)

type failedTraceGenerator struct{}

func (failedTraceGenerator) NextContext(context.Context) (int64, error) {
	return 0, errors.New("generator failed")
}

func TestTraceObserverPanicUsesErrorEnvelope(t *testing.T) {
	var logs bytes.Buffer
	lg := slog.New(slog.NewJSONHandler(&logs, nil))
	calls := 0
	r := router.New(lg, router.Options{Trace: []trace.Option{
		trace.WithGenerator(failedTraceGenerator{}),
		trace.WithGenerateError(func(error) { calls++; panic("private observer cause") }),
	}})
	reached := false
	r.Get("/test", func(w http.ResponseWriter, _ *http.Request) { reached = true; w.WriteHeader(200) })
	w := httptest.NewRecorder()
	require.NotPanics(t, func() { r.ServeHTTP(w, httptest.NewRequest("GET", "/test", nil)) })
	require.Equal(t, 1, calls)
	require.False(t, reached)
	require.Equal(t, 500, w.Code)
	var envelope respond.Envelope
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &envelope))
	require.Equal(t, 500, envelope.Code)
	require.False(t, envelope.Success)
	require.NotContains(t, w.Body.String(), "private observer cause")
	require.Equal(t, 1, strings.Count(logs.String(), `"msg":"panic recovered"`))
	require.Contains(t, logs.String(), "private observer cause")
	require.Contains(t, logs.String(), `"stack":`)
}

// Without an observer a generation failure must still be visible: the router
// renders the shared error envelope and logs the cause.
func TestTraceGenerationFailureUsesEnvelopeAndLogs(t *testing.T) {
	var logs bytes.Buffer
	lg := slog.New(slog.NewJSONHandler(&logs, nil))
	r := router.New(lg, router.Options{Trace: []trace.Option{trace.WithGenerator(failedTraceGenerator{})}})
	reached := false
	r.Get("/test", func(w http.ResponseWriter, _ *http.Request) { reached = true; w.WriteHeader(200) })
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/test", nil))
	require.False(t, reached)
	require.Equal(t, 500, w.Code)
	var envelope respond.Envelope
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &envelope))
	require.Equal(t, 500, envelope.Code)
	require.NotContains(t, w.Body.String(), "generator failed")
	require.Contains(t, logs.String(), "generator failed")
}

// Both recovery layers must propagate protocol aborts without appending JSON.
func TestOuterRecoveryPreservesCommittedAbort(t *testing.T) {
	var logs bytes.Buffer
	r := router.New(slog.New(slog.NewJSONHandler(&logs, nil)), router.Options{})
	r.Get("/stream", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte("partial"))
		panic("private failure after commitment")
	})
	w := httptest.NewRecorder()
	require.PanicsWithValue(t, http.ErrAbortHandler, func() {
		r.ServeHTTP(w, httptest.NewRequest("GET", "/stream", nil))
	})
	require.Equal(t, http.StatusAccepted, w.Code)
	require.Equal(t, "partial", w.Body.String())
	require.Equal(t, 1, strings.Count(logs.String(), `"msg":"panic recovered"`))
	require.Equal(t, 1, strings.Count(logs.String(), `"msg":"request completed"`))
}

type panickingTraceGenerator struct{ payload any }

func (g panickingTraceGenerator) NextContext(context.Context) (int64, error) { panic(g.payload) }

func TestTraceGeneratorPanicUsesConfiguredLogger(t *testing.T) {
	var logs bytes.Buffer
	lg := slog.New(slog.NewJSONHandler(&logs, nil))
	r := router.New(lg, router.Options{Trace: []trace.Option{trace.WithGenerator(panickingTraceGenerator{"generator panic"})}})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	require.Equal(t, http.StatusInternalServerError, w.Code)
	require.Equal(t, 1, strings.Count(logs.String(), `"msg":"panic recovered"`))
	require.Contains(t, logs.String(), "generator panic")
	require.NotContains(t, w.Body.String(), "generator panic")

	logs.Reset()
	r = router.New(lg, router.Options{Trace: []trace.Option{trace.WithGenerator(panickingTraceGenerator{http.ErrAbortHandler})}})
	require.PanicsWithValue(t, http.ErrAbortHandler, func() {
		r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	})
	require.NotContains(t, logs.String(), "panic recovered", "protocol abort must not be logged as an application panic")
	require.Contains(t, logs.String(), `"aborted":true`)
}

type deadlineTraceProbe struct{ bounded bool }

func (p *deadlineTraceProbe) NextContext(ctx context.Context) (int64, error) {
	_, p.bounded = ctx.Deadline()
	return 0, errors.New("generation failed")
}
func TestTraceFailureCompletesWithinRequestBoundary(t *testing.T) {
	probe := &deadlineTraceProbe{}
	var events []middleware.RequestEvent
	r := router.New(nil, router.Options{Trace: []trace.Option{trace.WithGenerator(probe)}, OnRequest: func(_ context.Context, e middleware.RequestEvent) { events = append(events, e) }})
	r.Get("/test", func(http.ResponseWriter, *http.Request) { t.Fatal("handler unexpectedly called") })
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/test", nil))
	require.Equal(t, 500, w.Code)
	require.True(t, probe.bounded)
	require.Len(t, events, 1)
	require.Equal(t, w.Code, events[0].Status)
}

func TestAccessLogUsesOnlySelectedTraceID(t *testing.T) {
	var logs bytes.Buffer
	r := router.New(slog.New(slog.NewJSONHandler(&logs, nil)), router.Options{})
	r.Get("/ok", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	ctx := trace.IntoContext(t.Context(), "parent-id")
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/ok", nil)
	req.Header.Set(trace.HeaderTraceID, "request-id")
	r.ServeHTTP(httptest.NewRecorder(), req)
	require.Equal(t, 1, strings.Count(logs.String(), `"trace_id":`), logs.String())
	require.Contains(t, logs.String(), `"trace_id":"request-id"`)
	require.NotContains(t, logs.String(), "parent-id")
}

func TestCompletionReusesRequestLogger(t *testing.T) {
	var logs bytes.Buffer
	var requestLogger, observerLogger *slog.Logger
	r := router.New(slog.New(slog.NewJSONHandler(&logs, nil)), router.Options{
		OnRequest: func(ctx context.Context, _ middleware.RequestEvent) {
			observerLogger = logger.FromContext(ctx)
			observerLogger.InfoContext(ctx, "observed")
		},
	})
	r.Get("/ok", func(w http.ResponseWriter, r *http.Request) {
		requestLogger = logger.FromContext(r.Context())
		w.WriteHeader(http.StatusNoContent)
	})
	for _, id := range []string{"first", "second"} {
		logs.Reset()
		req := httptest.NewRequest(http.MethodGet, "/ok", nil)
		req.Header.Set(trace.HeaderTraceID, id)
		r.ServeHTTP(httptest.NewRecorder(), req)
		require.NotNil(t, requestLogger)
		require.Same(t, requestLogger, observerLogger)
		require.Equal(t, 2, strings.Count(logs.String(), `"trace_id":"`+id+`"`))
	}
}

func TestSuccessfulCompletionUsesSelectedTraceID(t *testing.T) {
	var logs bytes.Buffer
	var seen string
	r := router.New(slog.New(slog.NewJSONHandler(&logs, nil)), router.Options{OnRequest: func(ctx context.Context, _ middleware.RequestEvent) { seen = trace.FromContext(ctx) }})
	r.Get("/ok", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/ok", nil))
	id := w.Header().Get(trace.HeaderTraceID)
	require.NotEmpty(t, id)
	require.Equal(t, id, seen)
	require.Contains(t, logs.String(), `"trace_id":"`+id+`"`)
}
