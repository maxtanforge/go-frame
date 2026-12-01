package router_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/maxtanforge/go-frame/auth/http"
	"github.com/maxtanforge/go-frame/auth/principal"
	"github.com/maxtanforge/go-frame/http/middleware"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/stretchr/testify/require"
)

// A request that matched a declared route but was rejected before dispatch,
// for lack of a credential, still belongs to that route in completion
// observations. Only requests that match no route are <unmatched>.
func TestRejectedRequestKeepsMatchedRoute(t *testing.T) {
	var mu sync.Mutex
	var routes []string
	verifier := auth.VerifyFunc(func(context.Context, string) (principal.Principal, error) {
		return principal.Principal{ID: "42", Issuer: "test"}, nil
	})
	item := respond.Adapter(respond.Handler(func(http.ResponseWriter, *http.Request) (any, error) { return "item", nil }))
	r, err := router.NewAuthenticated(slog.New(slog.NewTextHandler(io.Discard, nil)), router.AuthenticatedOptions{
		Verifier: verifier,
		Router: router.Options{DisableHealthMount: true, OnRequest: func(_ context.Context, e middleware.RequestEvent) {
			mu.Lock()
			defer mu.Unlock()
			routes = append(routes, e.Route)
		}},
		Routes: []router.Route{{Method: "GET", Path: "/items/{id}", Handler: item}},
	})
	require.NoError(t, err)
	for _, tc := range []struct {
		method, path, credential string
		status                   int
	}{
		{"GET", "/items/7", "", 401},
		{"GET", "/items/7", "Bearer ok", 200},
		{"GET", "/unknown", "Bearer ok", 404},
		{"PUT", "/items/7", "Bearer ok", 405},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		if tc.credential != "" {
			req.Header.Set("Authorization", tc.credential)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, tc.status, w.Code, "%s %s", tc.method, tc.path)
	}
	mu.Lock()
	defer mu.Unlock()
	require.Equal(t, []string{"/items/{id}", "/items/{id}", "<unmatched>", "<unmatched>"}, routes)
}
