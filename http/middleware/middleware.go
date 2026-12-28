// Package middleware provides request logging, cooperative deadlines and bounded admission.
package middleware

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/maxtanforge/go-frame/auth/principal"
	"github.com/maxtanforge/go-frame/internal/errdetail"
	"github.com/maxtanforge/go-frame/internal/requestmeta"
	"github.com/maxtanforge/go-frame/telemetry/logger"
	"github.com/maxtanforge/go-frame/telemetry/trace"
)

// RequestEvent is a completed request observation. Route is a template rather
// than the raw path, avoiding unbounded metric labels. Path is for logs only.
// Status zero means no response was committed before cancellation or abort.
type RequestEvent struct {
	OperationID, Module, Version string // Bounded, declared log metadata only.
	Method                       string // Original HTTP method; use MetricMethod for metric labels.
	MetricMethod                 string // Standard method or _OTHER, a bounded label set.
	Route                        string
	Path                         string // Encoded request path without query; never a metric label.
	Status                       int
	Bytes                        int64
	Duration                     time.Duration
	Canceled                     bool
	Aborted                      bool
	TimedOut                     bool // The request deadline expired before handler completion.
}

// AccessPolicy controls only access logs. Observers and operation events
// are independent. The zero value keeps every non-probe completion.
type AccessPolicy struct {
	// SkipSuccess matches exact route templates, optionally prefixed with
	// the HTTP method and a space. It never matches a raw URL.
	SkipSuccess []string
	// SlowThreshold retains and marks slow requests, even quiet probes.
	// Nonpositive values disable slow request detection.
	SlowThreshold time.Duration
	// SampleEvery keeps the first and then every Nth eligible success
	// across this middleware instance. Zero and one keep all.
	SampleEvery uint64
}

// AccessOptions controls completion logging and an optional metrics hook.
type AccessOptions struct {
	Policy      AccessPolicy
	OnRequest   func(context.Context, RequestEvent)
	QuietHealth bool
	// RedactPath selects requests whose logs use the route template and omit path parameters.
	RedactPath func(*http.Request) bool
}

// AccessLog injects the request logger and records one completion event. The
// callback must be fast and concurrency-safe; its panic is logged and isolated.
func AccessLog(base *slog.Logger, opts AccessOptions) func(http.Handler) http.Handler {
	skip := make(map[string]bool, len(opts.Policy.SkipSuccess))
	for _, key := range opts.Policy.SkipSuccess {
		skip[key] = true
	}
	var samples atomic.Uint64
	if base == nil {
		base = slog.Default()
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, changed := requestmeta.EnsureState(r.Context())
			if opts.RedactPath != nil && opts.RedactPath(r) {
				ctx = requestmeta.WithRedactedPath(ctx)
				changed = true
			}
			l := base
			if id := trace.FromContext(ctx); id != "" {
				l = l.With("trace_id", id)
			}
			if logger.FromContextOr(ctx, nil) != l {
				ctx = logger.IntoContext(ctx, l)
				changed = true
			}
			if changed {
				r = r.WithContext(ctx)
			}
			start := time.Now()
			path := requestmeta.Path(r)
			rw := &accessWriter{ResponseWriter: w}
			defer func() {
				completion := requestmeta.Finish(r.Context(), time.Now())
				failure := recover()
				if failure != nil {
					defer func() { panic(failure) }()
				}
				route := "<unmatched>"
				quietPath := r.URL.Path
				if rc := chi.RouteContext(r.Context()); rc != nil {
					if matched, ok := requestmeta.UndispatchedRoute(r.Context(), len(rc.RoutePatterns)); ok {
						route = matched
					} else if dispatched := rc.RoutePattern(); dispatched != "" {
						route = dispatched
					}
					// 挂载在子路由前缀下时按路由相对路径匹配，QuietHealth 不因挂载而失效。
					if rc.RoutePath != "" {
						quietPath = rc.RoutePath
					}
				}
				status := rw.Status()
				path = requestmeta.LogPath(r.Context(), path, route)
				canceled := errors.Is(completion.Err, context.Canceled)
				timedOut := errors.Is(completion.Err, context.DeadlineExceeded)
				if status == 0 && completion.Err == nil && failure == nil && !rw.Hijacked() {
					status = http.StatusOK
				}
				event := RequestEvent{Method: r.Method, MetricMethod: MetricMethod(r.Method), Route: route, Path: path, Status: status, Bytes: rw.BytesWritten(), Duration: completion.At.Sub(start), Canceled: canceled, Aborted: failure != nil, TimedOut: timedOut}
				op := requestmeta.Operation(r.Context())
				event.OperationID, event.Module, event.Version = op.ID, op.Module, op.Version
				completionCtx := r.Context()
				id, bound := requestmeta.Trace(completionCtx, base)
				// A parent context may carry a different trace. Emit only the
				// selected request ID, either as a binding or an explicit attribute.
				if id != "" {
					l = base
				}
				actor, hasActor := requestmeta.Actor(completionCtx)
				if opts.OnRequest != nil {
					if id != "" {
						l = bound
						if l == nil {
							l = base.With("trace_id", id)
						}
						completionCtx = logger.IntoContext(trace.IntoContext(completionCtx, id), l)
					}
					if hasActor {
						completionCtx = principal.IntoContext(completionCtx, actor)
					}
				}
				successful := status >= 200 && status < 400 && failure == nil && completion.Err == nil && !rw.Hijacked()
				threshold := opts.Policy.SlowThreshold
				if op.SlowThreshold > 0 {
					threshold = op.SlowThreshold
				}
				slow := threshold > 0 && event.Duration >= threshold
				quiet := false
				if successful && !slow {
					quiet = op.QuietSuccess || requestmeta.IsHealthProbe(r.Method, quietPath) && (opts.QuietHealth || requestmeta.QuietProbe(ctx))
					if !quiet && len(skip) != 0 && strings.HasPrefix(route, "/") {
						quiet = skip[route] || skip[r.Method+" "+route]
					}
					if n := opts.Policy.SampleEvery; !quiet && n > 1 {
						quiet = (samples.Add(1)-1)%n != 0
					}
				}
				if !quiet {
					level := slog.LevelInfo
					if status >= 500 || event.Aborted || event.TimedOut {
						level = slog.LevelError
					}
					if l.Enabled(completionCtx, level) {
						var storage [18]slog.Attr
						attrs := storage[:0]
						if id != "" && opts.OnRequest == nil {
							attrs = append(attrs, slog.String("trace_id", id))
						}
						if hasActor {
							attrs = append(attrs, slog.String("actor_id", actor.ID), slog.String("actor_name", actor.Name), slog.String("actor_issuer", actor.Issuer))
						}
						if event.OperationID != "" {
							attrs = append(attrs, slog.String("operation_id", event.OperationID))
						}
						if event.Module != "" {
							attrs = append(attrs, slog.String("module", event.Module))
						}
						if event.Version != "" {
							attrs = append(attrs, slog.String("version", event.Version))
						}
						if slow {
							attrs = append(attrs, slog.Bool("slow", true))
						}
						if timedOut {
							attrs = append(attrs, slog.Bool("timed_out", true))
						}
						attrs = append(attrs, slog.String("kind", "access"), slog.String("method", event.Method), slog.String("path", event.Path), slog.String("route", event.Route), slog.Int("status", event.Status), slog.Int64("bytes", event.Bytes), slog.Float64("duration_ms", float64(event.Duration)/float64(time.Millisecond)), slog.Bool("canceled", event.Canceled), slog.Bool("aborted", event.Aborted))
						l.LogAttrs(completionCtx, level, "request completed", attrs...)
					}
				}
				if opts.OnRequest != nil {
					observe(completionCtx, l, opts.OnRequest, event)
				}
			}()
			next.ServeHTTP(rw, r)
		})
	}
}

func observe(ctx context.Context, l *slog.Logger, f func(context.Context, RequestEvent), event RequestEvent) {
	defer func() {
		if p := recover(); p != nil {
			l.ErrorContext(ctx, "request observer panic", "panic", p)
		}
	}()
	f(ctx, event)
}

// Deadline sets a cooperative request deadline without racing a second writer.
// respond.Adapter maps expiry to 504 before committing its response. Native
// handlers own their response and must check ctx.Err() before writing. This
// does not forcibly terminate handlers and does not buffer streaming responses.
func Deadline(timeout time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if timeout <= 0 {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), timeout)
			defer cancel()
			defer func() {
				at := time.Now()
				if errdetail.ContextErrorAt(ctx, at) != nil {
					requestmeta.Finish(ctx, at)
				}
			}()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
