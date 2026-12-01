package requestmeta

import "net/http"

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
