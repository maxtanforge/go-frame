//go:build !race

package router_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

// Same request, verifier, sinks and response as BenchmarkJSONRoute. Allow
// runtime variation without turning elapsed time into a flaky gate.
func TestJSONRouteAllocationBudget(t *testing.T) {
	_, protected, observed := jsonRouteHandlers(t)
	for _, tc := range []struct {
		name    string
		handler http.Handler
		limit   float64
	}{
		{"Protected", protected, 48}, {"ProtectedWithLogsAndMetrics", observed, 78},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/me", nil)
			req.Header.Set("Authorization", "Bearer benchmark")
			w := &benchmarkWriter{header: make(http.Header)}
			allocs := testing.AllocsPerRun(200, func() {
				w.status, w.size = 0, 0
				clear(w.Header())
				tc.handler.ServeHTTP(w, req)
				if w.status != http.StatusOK || w.size == 0 {
					t.Fatal(w.status)
				}
			})
			t.Logf("%.0f allocations per request", allocs)
			require.LessOrEqual(t, allocs, tc.limit)
		})
	}
}
