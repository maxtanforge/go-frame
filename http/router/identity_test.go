package router_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	auth "github.com/maxtanforge/go-frame/auth/http"
	"github.com/maxtanforge/go-frame/auth/principal"
	"github.com/maxtanforge/go-frame/http/middleware"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/stretchr/testify/require"
)

func TestIdentityAndScopedAccess(t *testing.T) {
	type identity struct{ ID string }
	var calls, access int
	var seen middleware.RequestEvent
	opts := router.AuthenticatedOptions{Router: router.Options{DisableHealthMount: true, OnRequest: func(_ context.Context, e middleware.RequestEvent) { seen = e }}, Authenticate: auth.WithIdentity(func(_ context.Context, _ string) (identity, error) { calls++; return identity{ID: "user"}, nil }, func(i identity) principal.Principal { return principal.Principal{ID: i.ID, Issuer: "test"} }),
		Unauthorized: func(error) (int, string) { return 401, "missing" },
		Routes: []router.Route{
			{Method: "GET", Path: "/me", Contract: &router.Contract{OperationID: "me.read"}, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				id, ok := auth.Identity[identity](r.Context())
				require.True(t, ok)
				p, e := principal.Require(r.Context())
				require.NoError(t, e)
				require.Equal(t, p.ID, id.ID)
				w.WriteHeader(204)
			})},
			{Method: "GET", Path: "/file/{id}", Access: func(_ context.Context, in auth.AccessRequest) error {
				access++
				if in.Params["id"] != "abc" || in.Query.Get("signature") != "test" {
					return principal.ErrUnauthenticated
				}
				return nil
			}, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, ok := principal.FromContext(r.Context())
				require.False(t, ok)
				w.WriteHeader(204)
			})},
		}}
	r, e := router.NewAuthenticated(quietLogger(), opts)
	require.NoError(t, e)
	for _, tc := range []struct {
		path, token string
		want        int
	}{{"/me", "", 401}, {"/me", "Bearer ok", 204}, {"/file/abc?signature=test", "", 204}, {"/file/bad?signature=test", "Bearer ok", 401}, {"/file/abc?signature=x&signature=test", "", 400}} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", tc.path, nil)
		if tc.token != "" {
			req.Header.Set("Authorization", tc.token)
		}
		r.ServeHTTP(w, req)
		require.Equal(t, tc.want, w.Code)
		if tc.path == "/me" {
			require.Equal(t, "me.read", seen.OperationID)
		}
	}
	require.Equal(t, 1, calls)
	require.Equal(t, 2, access)
	opts.Verifier = auth.VerifyFunc(actorVerifier)
	_, e = router.NewAuthenticated(quietLogger(), opts)
	require.Error(t, e)
	_, e = router.NewDeclared(quietLogger(), router.DeclaredOptions{Routes: opts.Routes})
	require.Error(t, e)
}

func TestMatchedCannotRewriteResourceQueryBeforeAccess(t *testing.T) {
	calls := 0
	r, err := router.NewAuthenticated(quietLogger(), router.AuthenticatedOptions{
		Verifier: auth.VerifyFunc(actorVerifier),
		Routes: []router.Route{{Method: "GET", Path: "/asset", Handler: http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("handler called") }),
			Access: func(context.Context, auth.AccessRequest) error { calls++; return nil },
			Middleware: []router.Middleware{{Name: "query", Phase: router.Matched, Wrap: func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { r.URL.RawQuery = "changed=1"; next.ServeHTTP(w, r) })
			}}}}},
	})
	require.NoError(t, err)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/asset?original=1", nil))
	require.Equal(t, 500, w.Code)
	require.Zero(t, calls)
}
