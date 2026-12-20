// Package trace provides request correlation IDs, response headers and context propagation.
// 日志(RequestLog)与响应包络(respond)共用同一 traceId,是链路追踪的单一事实源。
//
// The default generator is a process-shared Snowflake with node 0. Deployments
// with multiple instances must inject generators with distinct node IDs.
// These are correlation IDs, not W3C trace contexts or trusted identity.
package trace

import (
	"context"
	"net/http"
	"strconv"

	"github.com/maxtanforge/go-frame/id"
	"github.com/maxtanforge/go-frame/internal/isnil"
)

// HeaderTraceID 上游注入与响应回写的头名。
const HeaderTraceID = "x-trace-id"

// Node 0 is always within NewSnowflake's validated range. Sharing the default
// keeps independent middleware instances in this process on one sequence.
var defaultSnowflake, _ = id.NewSnowflake(0)

// IDGenerator issues correlation IDs and must be safe for concurrent use.
// It receives the request context and must honor cancellation while waiting,
// as *id.Snowflake does when a millisecond sequence is exhausted.
type IDGenerator interface {
	NextContext(context.Context) (int64, error)
}

type settings struct {
	generator  IDGenerator
	onError    func(error)
	writeError func(http.ResponseWriter, *http.Request, error)
}

// Option configures correlation middleware at construction.
type Option func(*settings)

// WithGenerator selects a concurrent, context-aware generator. Nil uses the shared Snowflake.
func WithGenerator(g IDGenerator) Option {
	return func(s *settings) { s.generator = g }
}

// WithSnowflake uses the service's coordinated Snowflake generator.
func WithSnowflake(sf *id.Snowflake) Option { return WithGenerator(sf) }

// WithGenerateError observes ID generation failures on the request path.
func WithGenerateError(fn func(error)) Option {
	return func(s *settings) { s.onError = fn }
}

// WithErrorWriter renders generation failures. Standalone middleware defaults
// to a plain-text 500. A nil writer leaves the current default in place.
func WithErrorWriter(fn func(http.ResponseWriter, *http.Request, error)) Option {
	return func(s *settings) {
		if fn != nil {
			s.writeError = fn
		}
	}
}

// Middleware accepts upstream IDs of 1–128 ASCII letters, digits, '.', '_' or '-';
// absent or invalid IDs are replaced with a generated ID.
// 回写响应头并注入 ctx。A generation failure is reported to the configured observer,
// rejects the request without running the handler and never switches node or
// algorithm.
func Middleware(options ...Option) func(http.Handler) http.Handler {
	header := http.CanonicalHeaderKey(HeaderTraceID)
	var o settings
	for _, opt := range options {
		if opt != nil {
			opt(&o)
		}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tid := r.Header.Get(header)
			if !ValidID(tid) {
				var err error
				tid, err = generate(r.Context(), o.generator)
				if err != nil {
					if o.onError != nil {
						o.onError(err)
					}
					if o.writeError != nil {
						o.writeError(w, r, err)
						return
					}
					http.Error(w, "internal server error", http.StatusInternalServerError)
					return
				}
			}
			w.Header().Set(header, tid)
			next.ServeHTTP(w, r.WithContext(IntoContext(r.Context(), tid)))
		})
	}
}

// generate uses the configured generator or the shared default Snowflake.
func generate(ctx context.Context, g IDGenerator) (string, error) {
	if isnil.Check(g) {
		g = defaultSnowflake
	}
	n, err := g.NextContext(ctx)
	if err != nil {
		return "", err
	}
	return strconv.FormatInt(n, 10), nil
}

// ValidID checks the shared inbound/outbound correlation ID format: 1–128 ASCII
// letters, digits, dots, underscores or hyphens. Validity does not establish trust.
func ValidID(s string) bool {
	if len(s) == 0 || len(s) > 128 {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

type ctxKey struct{}

// IntoContext 把 traceId 挂进 ctx。
func IntoContext(ctx context.Context, tid string) context.Context {
	return context.WithValue(ctx, ctxKey{}, tid)
}

// FromContext 取 traceId;无则空串。
func FromContext(ctx context.Context) string {
	if tid, ok := ctx.Value(ctxKey{}).(string); ok {
		return tid
	}
	return ""
}
