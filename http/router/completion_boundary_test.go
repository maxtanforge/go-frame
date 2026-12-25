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
	"github.com/maxtanforge/go-frame/health"
	"github.com/maxtanforge/go-frame/http/endpoint"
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

func TestBuiltInProbeLogging(t *testing.T) {
	for _, mode := range []string{"middleware", "operations", "verbose"} {
		t.Run(mode, func(t *testing.T) {
			var logs bytes.Buffer
			var events []operation.Event
			var observations []middleware.RequestEvent
			checker, err := health.New(health.Options{})
			require.NoError(t, err)
			checker.SetReady(true)
			rec, err := operationhttp.New(operation.SinkFunc(func(_ context.Context, e operation.Event) error { events = append(events, e); return nil }), operationhttp.Options{})
			require.NoError(t, err)
			opts := router.DeclaredOptions{Router: router.Options{Health: checker, OnRequest: func(_ context.Context, e middleware.RequestEvent) { observations = append(observations, e) }}}
			if mode == "middleware" {
				opts.Router.QuietHealth = true
				opts.Router.Middleware = []func(http.Handler) http.Handler{rec.Middleware}
			} else {
				opts.Operations = rec
			}
			opts.Router.LogHealth = mode == "verbose"
			sub, err := router.NewDeclared(slog.New(slog.NewJSONHandler(&logs, nil)), opts)
			require.NoError(t, err)
			parent := chi.NewRouter()
			parent.Mount("/svc", sub)
			for _, path := range []string{"/healthz", "/readyz"} {
				for _, method := range []string{"GET", "HEAD"} {
					w := httptest.NewRecorder()
					parent.ServeHTTP(w, httptest.NewRequest(method, "/svc"+path+"?check=1", nil))
					require.Equal(t, 200, w.Code)
				}
			}
			require.Len(t, observations, 4)
			if mode == "verbose" {
				require.Len(t, events, 4)
				require.NotEmpty(t, logs.String())
			} else {
				require.Empty(t, events)
				require.Empty(t, logs.String())
			}
			checker.SetReady(false)
			logs.Reset()
			events = nil
			w := httptest.NewRecorder()
			parent.ServeHTTP(w, httptest.NewRequest("GET", "/svc/readyz", nil))
			require.Equal(t, 503, w.Code)
			require.Len(t, events, 1)
			require.Contains(t, logs.String(), "/readyz")
			require.Len(t, observations, 5)
		})
	}
}

func TestCustomReadyPathDoesNotInheritBuiltInSilence(t *testing.T) {
	var logs bytes.Buffer
	var events []operation.Event
	rec, err := operationhttp.New(operation.SinkFunc(func(_ context.Context, e operation.Event) error {
		events = append(events, e)
		return nil
	}), operationhttp.Options{})
	require.NoError(t, err)
	r := router.New(slog.New(slog.NewJSONHandler(&logs, nil)), router.Options{
		DisableHealthMount: true,
		Middleware:         []func(http.Handler) http.Handler{rec.Middleware},
	})
	r.Get("/readyz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/readyz", nil))
	require.Len(t, events, 1)
	require.Contains(t, logs.String(), "request completed")
}

func TestAccessPolicyOnlyFiltersFastSuccesses(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var logs bytes.Buffer
		var observed, recorded int
		rec, err := operationhttp.New(operation.SinkFunc(func(context.Context, operation.Event) error { recorded++; return nil }), operationhttp.Options{})
		require.NoError(t, err)
		skip := []string{"GET /items/{id}", "/metrics", "/other/42"}
		api := router.New(slog.New(slog.NewJSONHandler(&logs, nil)), router.Options{
			AccessLog:  middleware.AccessPolicy{SkipSuccess: skip, SlowThreshold: time.Second, SampleEvery: 2},
			Middleware: []func(http.Handler) http.Handler{rec.Middleware},
			OnRequest:  func(context.Context, middleware.RequestEvent) { observed++ },
		})
		clear(skip)
		h := func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Query().Get("mode") {
			case "slow":
				time.Sleep(time.Second)
			case "fail":
				w.WriteHeader(500)
				return
			case "deny":
				w.WriteHeader(401)
				return
			}
			w.WriteHeader(204)
		}
		api.Get("/items/{id}", h)
		api.Post("/items/{id}", h)
		api.Get("/other/{id}", h)
		api.Get("/metrics", h)
		for i, tc := range []struct {
			method, path string
			logged       bool
		}{
			{"GET", "/items/42", false}, {"GET", "/metrics", false},
			{"POST", "/items/42", true}, {"POST", "/items/43", false},
			{"GET", "/items/42?mode=slow", true}, {"GET", "/metrics?mode=fail", true},
			{"GET", "/items/42?mode=deny", true}, {"GET", "/other/42", true},
			{"POST", "/items/44", false},
		} {
			logs.Reset()
			req := httptest.NewRequest(tc.method, tc.path, nil)
			req.Header.Set(trace.HeaderTraceID, "policy-test")
			api.ServeHTTP(httptest.NewRecorder(), req)
			require.Equal(t, tc.logged, strings.Contains(logs.String(), "request completed"), tc.path)
			require.Equal(t, strings.Contains(tc.path, "mode=slow"), strings.Contains(logs.String(), `"slow":true`))
			require.Equal(t, i+1, observed)
			require.Equal(t, i+1, recorded)
		}
	})
}

func TestDeclaredAccessLogScope(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		type check struct {
			router.Meta `method:"GET" path:"/check"`
			Delay       int `query:"ms"`
		}
		h := func(_ context.Context, in *check) error {
			time.Sleep(time.Duration(in.Delay) * time.Millisecond)
			return nil
		}
		root := endpoint.NewGroup("/api")
		child := root.Group("/poll").AccessLog(router.RouteLog{QuietSuccess: true, SlowThreshold: time.Second})
		require.NoError(t, child.Bind(h))
		require.NoError(t, root.Group("/normal").Bind(h))
		group, err := root.Build()
		require.NoError(t, err)
		var logs bytes.Buffer
		var calls int
		api, err := router.NewDeclared(slog.New(slog.NewJSONHandler(&logs, nil)), router.DeclaredOptions{
			Groups: []router.Group{group},
			Router: router.Options{AccessLog: middleware.AccessPolicy{SlowThreshold: 2 * time.Second}, OnRequest: func(context.Context, middleware.RequestEvent) { calls++ }},
		})
		require.NoError(t, err)
		for i, tc := range []struct {
			path         string
			logged, slow bool
		}{
			{"poll/v1/check", false, false}, {"poll/v1/check?ms=oops", true, false},
			{"poll/v1/check?ms=1000", true, true}, {"normal/v1/check?ms=1000", true, false},
		} {
			logs.Reset()
			r := httptest.NewRequest("GET", "/api/"+tc.path, nil)
			r.Header.Set(trace.HeaderTraceID, "route-log")
			api.ServeHTTP(httptest.NewRecorder(), r)
			require.Equal(t, i+1, calls)
			require.Equal(t, tc.logged, strings.Contains(logs.String(), "request completed"), logs.String())
			require.Equal(t, tc.slow, strings.Contains(logs.String(), `"slow":true`))
		}
	})
}
