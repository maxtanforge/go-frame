package router_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/maxtanforge/go-frame/auth/http"
	"github.com/maxtanforge/go-frame/auth/principal"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/http/router"
)

type benchmarkWriter struct {
	header       http.Header
	status, size int
}

func (w *benchmarkWriter) Header() http.Header    { return w.header }
func (w *benchmarkWriter) WriteHeader(status int) { w.status = status }
func (w *benchmarkWriter) Write(p []byte) (int, error) {
	w.size += len(p)
	return len(p), nil
}

// Compare identical response and writer costs without network, disk or token I/O.
func BenchmarkJSONRoute(b *testing.B) {
	handler := respond.Adapter(func(http.ResponseWriter, *http.Request) (any, error) {
		return struct {
			ID string `json:"id"`
		}{ID: "42"}, nil
	})
	bare := chi.NewRouter()
	bare.Get("/me", handler)
	protected, err := router.NewAuthenticated(slog.New(slog.DiscardHandler), router.AuthenticatedOptions{
		Verifier: auth.VerifyFunc(func(context.Context, string) (principal.Principal, error) {
			return principal.Principal{ID: "42", Issuer: "benchmark"}, nil
		}),
		Routes: []router.Route{{Method: http.MethodGet, Path: "/me", Handler: handler}},
	})
	if err != nil {
		b.Fatal(err)
	}
	run := func(h http.Handler) func(*testing.B) {
		return func(b *testing.B) {
			req := httptest.NewRequest(http.MethodGet, "/me", nil)
			req.Header.Set("Authorization", "Bearer benchmark")
			w := &benchmarkWriter{header: make(http.Header)}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				w.status, w.size = 0, 0
				clear(w.Header())
				h.ServeHTTP(w, req)
				if w.status != http.StatusOK || w.size == 0 {
					b.Fatal(w.status)
				}
			}
		}
	}
	b.Run("Chi", run(bare))
	b.Run("Protected", run(protected))
}
