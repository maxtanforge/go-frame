package router_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	auth "github.com/maxtanforge/go-frame/auth/http"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/stretchr/testify/require"
)

func named(name string, phase router.Phase) router.Middleware {
	return router.Middleware{Name: name, Phase: phase, Wrap: func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			value, _ := router.Label(r.Context(), "feature")
			w.Header().Add("X-Chain", name+":"+value)
			next.ServeHTTP(w, r)
		})
	}}
}

func TestDeclaredWrappersAndLabels(t *testing.T) {
	before := named("before", router.Matched)
	before.Before = []string{"inline"}
	group := router.Group{Name: "items", Labels: router.Labels{"feature": "items", "version": "v1"},
		Middleware: []router.Middleware{before}, Routes: []router.Route{
			{Method: "GET", Path: "/items/{id}", Labels: router.Labels{"feature": "detail", "empty": ""}, Middleware: []router.Middleware{named("last", router.BeforeHandler)},
				Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					p, ok := router.Policy(r.Context())
					require.True(t, ok)
					require.True(t, p.Public)
					require.Equal(t, router.Labels{"feature": "detail", "version": "v1", "empty": ""}, p.Labels)
					require.Equal(t, []string{"outer", "before", "inline", "last"}, p.Middleware)
					p.Labels["feature"] = "mutated"
					p.Middleware[0] = "mutated"
					value, ok := router.Label(r.Context(), "feature")
					require.True(t, ok)
					require.Equal(t, "detail", value)
					_, ok = router.Label(r.Context(), "empty")
					require.True(t, ok)
					_, ok = router.Label(r.Context(), "missing")
					require.False(t, ok)
					w.WriteHeader(204)
				})},
			{Method: "GET", Path: "/items", Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })},
		}}
	opts := router.DeclaredOptions{Router: router.Options{DisableHealthMount: true},
		Middleware: []router.Middleware{named("inline", router.Matched), named("outer", router.Response)}, Groups: []router.Group{group}}
	r, err := router.NewDeclared(quietLogger(), opts)
	require.NoError(t, err)
	group.Labels["version"] = "bad"
	group.Routes[0].Labels["feature"] = "bad"
	group.Middleware[0].Name = "bad"
	before.Before[0] = "bad"
	opts.Middleware[0].Name = "bad"
	policies := r.Policies()
	require.Len(t, policies, 2)
	require.Equal(t, []router.Step{
		{Name: "outer", Scope: "application", Phase: "response"},
		{Name: "before", Scope: "group", Phase: "matched"},
		{Name: "inline", Scope: "application", Phase: "matched"},
		{Name: "last", Scope: "route", Phase: "before_handler"},
	}, policies[1].Execution)
	policies[1].Execution[0].Name = "changed"
	require.Equal(t, "outer", r.Policies()[1].Execution[0].Name)
	policies[1].Labels["feature"] = "changed"
	policies[1].Middleware[0] = "changed"
	for _, tc := range []struct {
		path string
		want []string
	}{
		{"/items/123", []string{"outer:detail", "before:detail", "inline:detail", "last:detail"}},
		{"/items", []string{"outer:items", "before:items", "inline:items"}},
		{"/items/456", []string{"outer:detail", "before:detail", "inline:detail", "last:detail"}},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
		require.Equal(t, 204, w.Code)
		require.Equal(t, tc.want, w.Header().Values("X-Chain"))
	}
	require.Equal(t, "detail", r.Policies()[1].Labels["feature"])
	require.Equal(t, "outer", r.Policies()[1].Middleware[0])
	require.Equal(t, "last", group.Routes[0].Middleware[0].Name)
}

func TestAuthenticatedWrappersDoesNotChangeAccess(t *testing.T) {
	opts := router.AuthenticatedOptions{Router: router.Options{DisableHealthMount: true},
		Middleware: []router.Middleware{named("matched", router.Matched), named("after", router.AuthenticatedPhase)},
		Routes: []router.Route{{Method: "GET", Path: "/me", Labels: router.Labels{"feature": "profile", "public": "true"},
			Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })}}}
	_, err := router.NewAuthenticated(quietLogger(), opts)
	require.Error(t, err)
	opts.Verifier = auth.VerifyFunc(actorVerifier)
	r, err := router.NewAuthenticated(quietLogger(), opts)
	require.NoError(t, err)
	require.False(t, r.Policies()[0].Public)
	for _, authorized := range []bool{false, true} {
		req := httptest.NewRequest("GET", "/me", nil)
		if authorized {
			req.Header.Set("Authorization", "Bearer valid")
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if authorized {
			require.Equal(t, 204, w.Code)
			require.Equal(t, []string{"matched:profile", "after:profile"}, w.Header().Values("X-Chain"))
		} else {
			require.Equal(t, 401, w.Code)
			require.Equal(t, []string{"matched:profile"}, w.Header().Values("X-Chain"))
		}
	}
}

func TestDeclaredStartupErrors(t *testing.T) {
	m := named("one", router.Matched)
	for _, tc := range []struct {
		name    string
		entries []router.Middleware
		meta    router.Labels
	}{
		{"duplicate name", []router.Middleware{m, m}, nil},
		{"nil wrapper", []router.Middleware{{Name: "bad", Phase: router.Response}}, nil},
		{"authentication phase", []router.Middleware{named("one", router.AuthenticatedPhase)}, nil},
		{"bad metadata", nil, router.Labels{"": "bad"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := router.NewDeclared(quietLogger(), router.DeclaredOptions{Middleware: tc.entries, Routes: []router.Route{{
				Method: "GET", Path: "/test", Labels: tc.meta, Handler: http.NotFoundHandler(),
			}}})
			require.Error(t, err)
			require.Nil(t, r)
		})
	}
}

func TestExplicitAuthenticationCannotBeOverridden(t *testing.T) {
	_, err := router.NewAuthenticated(quietLogger(), router.AuthenticatedOptions{
		Verifier:        auth.VerifyFunc(actorVerifier),
		Routes:          []router.Route{{Method: "GET", Path: "/protected", RequireAuth: true, Handler: http.NotFoundHandler()}},
		PublicEndpoints: []auth.Endpoint{{Method: "GET", Path: "/protected"}},
	})
	require.Error(t, err)
}
