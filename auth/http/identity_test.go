package auth_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/maxtanforge/go-frame/auth/http"
	"github.com/maxtanforge/go-frame/auth/principal"
	"github.com/maxtanforge/go-frame/http/httperror"
	"github.com/maxtanforge/go-frame/internal/requestmeta"
	"github.com/stretchr/testify/require"
)

func TestRequirePublishesOnlyVerifiedIdentity(t *testing.T) {
	type session struct{ UserID string }
	verify := func(_ context.Context, raw string) (session, error) {
		switch raw {
		case "good":
			return session{"42"}, nil
		case "invalid-actor":
			return session{}, nil
		default:
			return session{}, principal.ErrUnauthenticated
		}
	}
	actor := func(s session) principal.Principal { return principal.Principal{ID: s.UserID, Issuer: "test"} }
	require.Nil(t, auth.WithIdentity(verify, nil))
	require.Nil(t, auth.WithIdentity(nil, actor))
	checks := 0
	endpoints := []auth.Endpoint{{Method: "GET", Path: "/login"}}
	guard, err := auth.New(nil, auth.Options{
		PublicEndpoints: endpoints,
		Authenticate:    auth.WithIdentity(verify, actor),
		Check: func(ctx context.Context, p principal.Principal) error {
			checks++
			s, ok := auth.Identity[session](ctx)
			require.True(t, ok)
			require.Equal(t, actor(s), p)
			return nil
		},
		Unauthorized: func(err error) (int, string) {
			require.ErrorIs(t, err, principal.ErrUnauthenticated)
			return 4001, "Sign in again"
		},
	})
	require.NoError(t, err)
	endpoints[0].Path = "/changed"
	guard.PublicEndpoints()[0].Path = "/copy"
	require.Equal(t, "/login", guard.PublicEndpoints()[0].Path)
	h := guard.Require(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, ok := auth.Identity[session](r.Context())
		require.True(t, ok)
		require.Equal(t, session{"42"}, s)
		_, ok = auth.Identity[string](r.Context())
		require.False(t, ok)
		w.WriteHeader(http.StatusNoContent)
	}))
	for _, token := range []string{"rejected", "invalid-actor", "good"} {
		r := httptest.NewRequest("GET", "/login", nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		_, ok := auth.Identity[session](r.Context())
		require.False(t, ok)
		if token == "good" {
			require.Equal(t, 204, w.Code)
			continue
		}
		require.Zero(t, checks)
		require.Equal(t, 401, w.Code)
		require.Equal(t, "Bearer", w.Header().Get("WWW-Authenticate"))
		require.Contains(t, w.Body.String(), "Sign in again")
		require.Contains(t, w.Body.String(), "4001")
	}
	require.Equal(t, 1, checks)
}

func TestResourceAccessReceivesMatchedParamsWithoutActor(t *testing.T) {
	endpoint := auth.Endpoint{Method: "GET", Path: "/files/{id}"}
	for _, tc := range []struct {
		name, method, target string
		want                 int
	}{
		{"allowed", "GET", "/files/7?view=full", 204},
		{"denied", "GET", "/files/7?view=other", 403},
		{"duplicate", "GET", "/files/7?view=a&view=b", 400},
		{"invalid query", "GET", "/files/7?view=%zz", 400},
		{"wrong method", "POST", "/files/7", 400},
		{"encoded path", "GET", "/files/%37", 400},
		{"overflow", "GET", "/files/7", 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := requestmeta.Ensure(t.Context())
			id := "7"
			if tc.name == "overflow" {
				id = strings.Repeat("x", 16<<10)
			}
			requestmeta.PublishParams(ctx, []string{"id"}, []string{id})
			checked := false
			wrap := auth.Resource(endpoint, func(_ context.Context, access auth.AccessRequest) error {
				checked = true
				require.Equal(t, endpoint, access.Endpoint)
				require.Equal(t, "7", access.Params["id"])
				if access.Query.Get("view") != "full" {
					return &httperror.Error{Status: 403}
				}
				return nil
			})
			h := wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, ok := principal.FromContext(r.Context())
				require.False(t, ok)
				w.WriteHeader(204)
			}))
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequestWithContext(ctx, tc.method, tc.target, nil))
			require.Equal(t, tc.want, w.Code)
			require.Equal(t, tc.want != 400, checked)
		})
	}
}

func TestResolveIdentityKeepsVerifiedActor(t *testing.T) {
	actor := principal.Principal{ID: "1", Issuer: "accounts", TokenID: "original", Name: "Alice"}
	verify := auth.VerifyFunc(func(context.Context, string) (principal.Principal, error) { return actor, nil })
	resolve := func(ctx context.Context, p principal.Principal) (string, error) {
		require.Equal(t, actor, p)
		_, ok := principal.FromContext(ctx)
		require.False(t, ok)
		return "business snapshot", nil
	}
	require.Nil(t, auth.ResolveIdentity(auth.VerifyFunc(nil), resolve))
	require.Nil(t, auth.ResolveIdentity[string](verify, nil))
	guard, err := auth.New(nil, auth.Options{Authenticate: auth.ResolveIdentity(verify, resolve)})
	require.NoError(t, err)
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Authorization", "Bearer valid")
	w := httptest.NewRecorder()
	guard.Require(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal.FromContext(r.Context())
		require.True(t, ok)
		require.Equal(t, actor, p)
		snapshot, ok := auth.Identity[string](r.Context())
		require.True(t, ok)
		require.Equal(t, "business snapshot", snapshot)
		w.WriteHeader(204)
	})).ServeHTTP(w, req)
	require.Equal(t, 204, w.Code)
}

func BenchmarkResolveIdentity(b *testing.B) {
	verify := auth.VerifyFunc(func(context.Context, string) (principal.Principal, error) {
		return principal.Principal{ID: "42", Issuer: "bench"}, nil
	})
	resolve := auth.ResolveIdentity(verify, func(_ context.Context, p principal.Principal) (string, error) { return p.ID, nil })
	ctx := b.Context()
	b.ReportAllocs()
	for b.Loop() {
		if _, err := resolve(ctx, "credential"); err != nil {
			b.Fatal(err)
		}
	}
}
