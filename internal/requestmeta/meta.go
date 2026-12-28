// Package requestmeta shares bounded observation state across middleware context
// copies. Business identity remains a separate immutable principal value.
package requestmeta

import (
	"context"
	"log/slog"
	"maps"
	"sync"
	"time"

	"github.com/maxtanforge/go-frame/auth/principal"
	"github.com/maxtanforge/go-frame/internal/errdetail"
)

type key struct{}
type State struct {
	mu                     sync.Mutex
	traceID                string
	traceBase, traceLogger *slog.Logger
	actor                  principal.Principal
	set                    bool
	quietProbe             bool
	completion             Completion
	route                  string
	routeDepth             int
	operation              OperationInfo
	params                 map[string]string
	paramsTooLarge         bool
}

// PublishTraceID makes the router's selected ID available to its outer completion observer.
func PublishTraceID(ctx context.Context, id string) {
	if s, ok := ctx.Value(key{}).(*State); ok {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.traceID = id
		s.traceBase, s.traceLogger = nil, nil
	}
}

// PublishTraceLogger shares only the trace-bound logger, before authentication
// adds actor fields. The observer may have a different base logger.
func PublishTraceLogger(ctx context.Context, base, bound *slog.Logger) {
	if s, ok := ctx.Value(key{}).(*State); ok {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.traceBase, s.traceLogger = base, bound
	}
}

func Trace(ctx context.Context, base *slog.Logger) (string, *slog.Logger) {
	if s, ok := ctx.Value(key{}).(*State); ok {
		s.mu.Lock()
		defer s.mu.Unlock()
		if base == s.traceBase {
			return s.traceID, s.traceLogger
		}
		return s.traceID, nil
	}
	return "", nil
}

func TraceID(ctx context.Context) string {
	id, _ := Trace(ctx, nil)
	return id
}

// PublishRoute records the route a gate matched before chi dispatch, so
// completion observers can attribute requests that are rejected before
// routing. depth is the number of patterns already dispatched by chi.
func PublishRoute(ctx context.Context, route string, depth int) {
	s, ok := ctx.Value(key{}).(*State)
	if !ok || route == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.route == "" || depth > s.routeDepth {
		s.route = route
		s.routeDepth = depth
	}
}

// UndispatchedRoute returns the gate match while chi is still at the gate's depth.
func UndispatchedRoute(ctx context.Context, depth int) (string, bool) {
	if s, ok := ctx.Value(key{}).(*State); ok {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.route, s.route != "" && depth == s.routeDepth
	}
	return "", false
}

// PublishParams merges named route parameters before/after routing. Internal
// catch-all mount keys are excluded. Bound retained copies to 16 KiB.
func PublishParams(ctx context.Context, keys, values []string) {
	s, ok := ctx.Value(key{}).(*State)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.paramsTooLarge {
		return
	}
	for i, key := range keys {
		if key == "" || key == "*" || i >= len(values) {
			continue
		}
		if len(key)+len(values[i]) > 16<<10 {
			s.params, s.paramsTooLarge = nil, true
			return
		}
		if s.params == nil {
			s.params = make(map[string]string)
		}
		s.params[key] = values[i]
		total := 0
		for name, value := range s.params {
			total += len(name) + len(value)
		}
		if total > 16<<10 {
			s.params, s.paramsTooLarge = nil, true
			return
		}
	}
}

func Params(ctx context.Context) (map[string]string, bool) {
	if s, ok := ctx.Value(key{}).(*State); ok {
		s.mu.Lock()
		defer s.mu.Unlock()
		return maps.Clone(s.params), s.paramsTooLarge
	}
	return nil, false
}

// Completion is the timestamp and request error observed at handler return.
type Completion struct {
	At  time.Time
	Err error
}

// Finish records and returns the first handler completion. Access and
// operation observers share both its timestamp and cancellation outcome.
func Finish(ctx context.Context, at time.Time) Completion {
	s, ok := ctx.Value(key{}).(*State)
	if !ok {
		return Completion{At: at, Err: errdetail.ContextErrorAt(ctx, at)}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.completion.At.IsZero() {
		s.completion = Completion{At: at, Err: errdetail.ContextErrorAt(ctx, at)}
	}
	return s.completion
}

func Ensure(ctx context.Context) context.Context {
	ctx, _ = EnsureState(ctx)
	return ctx
}

// EnsureState reports whether a new context was created. Callers can avoid
// copying the HTTP request when an outer layer already installed the state.
func EnsureState(ctx context.Context) (context.Context, bool) {
	if _, ok := ctx.Value(key{}).(*State); ok {
		return ctx, false
	}
	return context.WithValue(ctx, key{}, &State{}), true
}

func Publish(ctx context.Context, p principal.Principal) bool {
	s, ok := ctx.Value(key{}).(*State)
	if !ok || p.Validate() != nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.set {
		return s.actor == p
	}
	s.actor = p
	s.set = true
	return true
}
func Actor(ctx context.Context) (principal.Principal, bool) {
	s, ok := ctx.Value(key{}).(*State)
	if !ok {
		return principal.Principal{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.actor, s.set
}

// OperationInfo is the matched route snapshot used by completion observers.
type OperationInfo struct {
	ID, Module, Version string
	QuietSuccess        bool
	SlowThreshold       time.Duration
}

func PublishOperation(ctx context.Context, info OperationInfo) {
	if s, ok := ctx.Value(key{}).(*State); ok {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.operation = info
	}
}

func Operation(ctx context.Context) OperationInfo {
	if s, ok := ctx.Value(key{}).(*State); ok {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.operation
	}
	return OperationInfo{}
}
