package requestmeta

import (
	"context"
	"net/http"
)

type redactedPathKey struct{}

func WithRedactedPath(ctx context.Context) context.Context {
	return context.WithValue(ctx, redactedPathKey{}, true)
}

func PathRedacted(ctx context.Context) bool {
	return ctx.Value(redactedPathKey{}) == true
}

// LogPath substitutes a bounded route template even when dispatch was rejected.
func LogPath(ctx context.Context, actual, route string) string {
	if !PathRedacted(ctx) {
		return actual
	}
	if route == "" || len(route) > 2048 {
		return "<route>"
	}
	return route
}

// IsHealthProbe matches the methods and router-relative paths of the built-in probes.
func IsHealthProbe(method, path string) bool {
	return (method == http.MethodGet || method == http.MethodHead) && (path == "/healthz" || path == "/readyz")
}

// Path captures the encoded request path without query parameters. Encoding
// keeps control characters out of logs; oversized paths use a bounded marker.
func Path(r *http.Request) string {
	path := r.URL.EscapedPath()
	if len(path) > 2048 {
		return "<path>"
	}
	return path
}

// MarkQuietProbe publishes a probe decision to both completion observers.
// The observers still check their own outcome before suppressing a record.
func MarkQuietProbe(ctx context.Context) {
	if s, ok := ctx.Value(key{}).(*State); ok {
		s.mu.Lock()
		s.quietProbe = true
		s.mu.Unlock()
	}
}

func QuietProbe(ctx context.Context) bool {
	if s, ok := ctx.Value(key{}).(*State); ok {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.quietProbe
	}
	return false
}
