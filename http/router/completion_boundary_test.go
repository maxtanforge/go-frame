package router_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/maxtanforge/go-frame/http/httperror"
	"github.com/maxtanforge/go-frame/http/middleware"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/telemetry/operation"
	operationhttp "github.com/maxtanforge/go-frame/telemetry/operation/http"
	"github.com/maxtanforge/go-frame/telemetry/trace"
	"github.com/stretchr/testify/require"
)

type traceErrorGenerator struct{ cause error }

func (g traceErrorGenerator) NextContext(context.Context) (int64, error) { return 0, g.cause }

func TestTraceGenerationHidesApplicationError(t *testing.T) {
	cause := &httperror.Error{Status: 403, Code: 912, Message: "generator private detail"}
	var logs bytes.Buffer
	r := router.New(slog.New(slog.NewJSONHandler(&logs, nil)), router.Options{Trace: []trace.Option{trace.WithGenerator(traceErrorGenerator{cause})}})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/healthz", nil))
	require.Equal(t, 500, w.Code)
	var envelope respond.Envelope
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &envelope))
	require.Equal(t, 500, envelope.Code)
	require.False(t, envelope.Success)
	require.NotContains(t, w.Body.String(), cause.Message)
	require.Contains(t, logs.String(), cause.Message)

	r = router.New(nil, router.Options{Trace: []trace.Option{trace.WithGenerator(traceErrorGenerator{cause}), trace.WithErrorWriter(func(w http.ResponseWriter, _ *http.Request, err error) {
		require.ErrorIs(t, err, cause)
		w.WriteHeader(503)
	})}})
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/healthz", nil))
	require.Equal(t, 503, w.Code)
}

func TestMountedRouteCompletion(t *testing.T) {
	var observed, recorded []string
	recorder, err := operationhttp.New(operation.SinkFunc(func(_ context.Context, e operation.Event) error { recorded = append(recorded, e.Route); return nil }), operationhttp.Options{})
	require.NoError(t, err)
	r, err := router.NewAuthenticated(nil, router.AuthenticatedOptions{
		Router:   router.Options{DisableHealthMount: true, OnRequest: func(_ context.Context, e middleware.RequestEvent) { observed = append(observed, e.Route) }},
		Verifier: stubVerifier{}, Operations: recorder,
		Routes: []router.Route{{Method: "GET", Path: "/items/{id}", Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) })}},
	})
	require.NoError(t, err)
	root := chi.NewRouter()
	root.Mount("/api", r)
	for _, status := range []int{401, 200} {
		req := httptest.NewRequest("GET", "/api/items/7", nil)
		if status == 200 {
			req.Header.Set("Authorization", "Bearer valid")
		}
		w := httptest.NewRecorder()
		root.ServeHTTP(w, req)
		require.Equal(t, status, w.Code)
	}
	expected := []string{"/api/items/{id}", "/api/items/{id}"}
	require.Equal(t, expected, observed)
	require.Equal(t, []string{"/items/{id}", "/items/{id}"}, recorded)
}

func TestQuietHealthRetainsInterruptedProbe(t *testing.T) {
	for _, outcome := range []operation.Outcome{operation.Aborted, operation.Canceled} {
		t.Run(string(outcome), func(t *testing.T) {
			var logs bytes.Buffer
			var events []operation.Event
			rec, err := operationhttp.New(operation.SinkFunc(func(_ context.Context, e operation.Event) error { events = append(events, e); return nil }), operationhttp.Options{QuietHealth: true})
			require.NoError(t, err)
			r := router.New(slog.New(slog.NewJSONHandler(&logs, nil)), router.Options{DisableHealthMount: true, QuietHealth: true, Middleware: []func(http.Handler) http.Handler{rec.Middleware}})
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			r.Get("/readyz", func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(200)
				if outcome == operation.Aborted {
					panic(http.ErrAbortHandler)
				}
				cancel()
			})
			serve := func() {
				r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/readyz", nil).WithContext(ctx))
			}
			if outcome == operation.Aborted {
				require.PanicsWithValue(t, http.ErrAbortHandler, serve)
			} else {
				serve()
			}
			require.Contains(t, logs.String(), "request completed")
			require.Len(t, events, 1)
			require.Equal(t, 200, events[0].Status)
			require.Equal(t, outcome, events[0].Outcome)
		})
	}
}

func TestQuietHealthRetainsRouterTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, withRecorder := range []bool{false, true} {
			var logs bytes.Buffer
			var observed middleware.RequestEvent
			opts := router.Options{QuietHealth: true, DisableHealthMount: true, Timeout: time.Second,
				OnRequest: func(_ context.Context, e middleware.RequestEvent) { observed = e }}
			var recorded operation.Event
			if withRecorder {
				rec, err := operationhttp.New(operation.SinkFunc(func(_ context.Context, e operation.Event) error { recorded = e; return nil }), operationhttp.Options{QuietHealth: true})
				require.NoError(t, err)
				opts.Middleware = []func(http.Handler) http.Handler{rec.Middleware}
			}
			r := router.New(slog.New(slog.NewJSONHandler(&logs, nil)), opts)
			r.Get("/readyz", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200); <-r.Context().Done() })
			req := httptest.NewRequest("GET", "/readyz", nil)
			req.Header.Set(trace.HeaderTraceID, "deadline-test")
			r.ServeHTTP(httptest.NewRecorder(), req)
			require.Contains(t, logs.String(), `"timed_out":true`)
			require.Equal(t, 200, observed.Status)
			require.True(t, observed.TimedOut)
			if withRecorder {
				require.Equal(t, operation.Failed, recorded.Outcome)
			}
		}
	})
}

func TestSensitivePathUsesTemplateInBothLogs(t *testing.T) {
	var logs bytes.Buffer
	var recorded operation.Event
	rec, err := operationhttp.New(operation.SinkFunc(func(_ context.Context, e operation.Event) error { recorded = e; return nil }), operationhttp.Options{})
	require.NoError(t, err)
	r := router.New(slog.New(slog.NewJSONHandler(&logs, nil)), router.Options{
		RedactPath: func(r *http.Request) bool { return strings.HasPrefix(r.URL.Path, "/reset/") },
		Middleware: []func(http.Handler) http.Handler{rec.Middleware},
	})
	r.Get("/reset/{code}", func(http.ResponseWriter, *http.Request) {})
	for _, method := range []string{"GET", "DELETE"} {
		logs.Reset()
		r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(method, "/reset/private-value", nil))
		require.NotContains(t, logs.String(), "private-value")
		require.NotContains(t, recorded.Path, "private-value")
		require.NotContains(t, string(recorded.Request), "private-value")
		if method == "GET" {
			require.Equal(t, "/reset/{code}", recorded.Path)
			require.Contains(t, logs.String(), `"path":"/reset/{code}"`)
		}
	}
}

func TestSensitivePathBeforeAuthentication(t *testing.T) {
	var logs bytes.Buffer
	rec, err := operationhttp.New(operation.NewSlogSink(slog.New(slog.NewJSONHandler(&logs, nil))), operationhttp.Options{})
	require.NoError(t, err)
	r, err := router.NewAuthenticated(slog.New(slog.NewJSONHandler(&logs, nil)), router.AuthenticatedOptions{
		Router:   router.Options{DisableHealthMount: true, RedactPath: func(*http.Request) bool { return true }},
		Verifier: stubVerifier{}, Operations: rec,
		Routes: []router.Route{{Method: "GET", Path: "/reset/{code}", Handler: http.NotFoundHandler()}},
	})
	require.NoError(t, err)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/reset/private-value", nil))
	require.Equal(t, 401, w.Code)
	require.Contains(t, logs.String(), `"kind":"access"`)
	require.Contains(t, logs.String(), `"kind":"operation"`)
	require.Contains(t, logs.String(), `"path":"/reset/{code}"`)
	require.NotContains(t, logs.String(), "private-value")
}

func TestWrappedChildRouteCompletion(t *testing.T) {
	var observed string
	r, err := router.NewAuthenticated(nil, router.AuthenticatedOptions{
		Router:   router.Options{OnRequest: func(_ context.Context, e middleware.RequestEvent) { observed = e.Route }},
		Verifier: stubVerifier{},
	})
	require.NoError(t, err)
	child := chi.NewRouter()
	child.Get("/items/{id}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	r.Mount("/v1", http.HandlerFunc(child.ServeHTTP))
	req := httptest.NewRequest(http.MethodGet, "/v1/items/42", nil)
	req.Header.Set("Authorization", "Bearer valid")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusNoContent, w.Code)
	require.Equal(t, "/v1/items/{id}", observed)
}

func TestQuietHealthRetainsBusinessMethods(t *testing.T) {
	var logs bytes.Buffer
	var events []operation.Event
	rec, err := operationhttp.New(operation.SinkFunc(func(_ context.Context, e operation.Event) error {
		events = append(events, e)
		return nil
	}), operationhttp.Options{QuietHealth: true})
	require.NoError(t, err)
	r := router.New(slog.New(slog.NewJSONHandler(&logs, nil)), router.Options{
		QuietHealth: true, DisableHealthMount: true, Middleware: []func(http.Handler) http.Handler{rec.Middleware},
	})
	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodPost} {
		r.MethodFunc(method, "/readyz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(method, "/readyz", nil))
		require.Equal(t, http.StatusNoContent, w.Code)
	}
	require.Len(t, events, 1)
	require.Equal(t, http.MethodPost, events[0].Method)
	require.Contains(t, logs.String(), `"method":"POST"`)
	require.NotContains(t, logs.String(), `"method":"GET"`)
	require.NotContains(t, logs.String(), `"method":"HEAD"`)
}
