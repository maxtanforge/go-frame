package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	auth "github.com/maxtanforge/go-frame/auth/http"
	"github.com/maxtanforge/go-frame/auth/principal"
	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/httperror"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/stretchr/testify/require"
)

type account struct {
	ID    string
	Admin bool
}
type sendReq struct {
	router.Meta `method:"POST" path:"/send" operationId:"message.send"`
}
type callbackReq struct {
	router.Meta `method:"GET" path:"/callback" operationId:"message.callback"`
}

// The application owns its identity, permission decisions and public error codes.
func TestMessagePolicies(t *testing.T) {
	forbidden := errors.New("administrator required")
	calls := 0
	verify := func(_ context.Context, token string) (account, error) {
		calls++
		switch token {
		case "admin":
			return account{ID: "1", Admin: true}, nil
		case "member":
			return account{ID: "2"}, nil
		default:
			return account{}, principal.ErrUnauthenticated
		}
	}
	admin := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			actor, ok := auth.Identity[account](r.Context())
			if !ok || !actor.Admin {
				respond.WriteError(w, r, forbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
	root := endpoint.NewGroup("/messages")
	require.NoError(t, root.With(admin).RequireAuth().Bind(func(ctx context.Context, _ *sendReq) (string, error) {
		actor, err := principal.Require(ctx)
		return actor.ID, err
	}))
	require.NoError(t, root.Public().Bind(func(context.Context, *callbackReq) (string, error) { return "received", nil }))
	group, err := root.Build()
	require.NoError(t, err)
	var events []respond.ErrorEvent
	policy := &respond.ErrorPolicy{
		MapError: func(err error) error {
			if errors.Is(err, forbidden) {
				return &httperror.Error{Status: 403, Code: 40301, Message: "没有发送权限"}
			}
			return err
		},
		OnError: func(_ context.Context, ev respond.ErrorEvent) { events = append(events, ev) },
	}
	api, err := router.NewAuthenticated(slog.New(slog.NewTextHandler(io.Discard, nil)), router.AuthenticatedOptions{
		Router:       router.Options{Errors: policy, DisableHealthMount: true},
		Groups:       []router.Group{group},
		Authenticate: auth.WithIdentity(verify, func(id account) principal.Principal { return principal.Principal{ID: id.ID, Issuer: "accounts"} }),
	})
	require.NoError(t, err)
	for _, tc := range []struct {
		path           string
		credentials    []string
		status, checks int
	}{
		{"send", nil, 401, 0}, {"send", []string{"Bearer admin", "Bearer member"}, 401, 0},
		{"send", []string{"Bearer expired"}, 401, 1}, {"send", []string{"Bearer member"}, 403, 1},
		{"send", []string{"Bearer admin"}, 200, 1}, {"callback", nil, 200, 0},
	} {
		calls = 0
		events = nil
		method := "POST"
		if tc.path == "callback" {
			method = "GET"
		}
		req := httptest.NewRequest(method, "/messages/v1/"+tc.path, strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		for _, raw := range tc.credentials {
			req.Header.Add("Authorization", raw)
		}
		w := httptest.NewRecorder()
		api.ServeHTTP(w, req)
		require.Equal(t, tc.status, w.Code, w.Body.String())
		require.Equal(t, tc.checks, calls)
		if tc.status >= 400 {
			require.Len(t, events, 1)
			require.Equal(t, "message.send", events[0].OperationID)
			require.NotEmpty(t, events[0].TraceID)
			if tc.status == 403 {
				require.ErrorIs(t, events[0].Err, forbidden)
				require.Equal(t, 40301, events[0].Code)
				require.NotContains(t, w.Body.String(), forbidden.Error())
			}
		} else {
			require.Empty(t, events)
		}
	}
}

// The portal permits one legacy header or one standard Bearer token.
// It never silently chooses among conflicting credentials.
func portalToken(r *http.Request) (string, error) {
	legacy := r.Header.Values("Access-Token")
	if len(legacy) == 0 {
		return auth.Bearer(r)
	}
	if len(legacy) != 1 || len(r.Header.Values("Authorization")) != 0 || strings.Contains(legacy[0], ",") {
		return "", &httperror.Error{Status: 400, Message: "凭据来源冲突"}
	}
	if strings.ContainsAny(legacy[0], " \t\r\n") {
		return "", principal.ErrUnauthenticated
	}
	return legacy[0], nil
}
func TestPortalCredentialSources(t *testing.T) {
	calls := 0
	a, err := auth.New(auth.VerifyFunc(func(_ context.Context, raw string) (principal.Principal, error) {
		calls++
		if raw != "valid" {
			return principal.Principal{}, principal.ErrUnauthenticated
		}
		return principal.Principal{ID: "1", Issuer: "accounts"}, nil
	}), auth.Options{Extract: portalToken})
	require.NoError(t, err)
	h := a.Optional(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }))
	for _, tc := range []struct {
		bearer, legacy []string
		status, checks int
	}{
		{nil, nil, 204, 0}, {[]string{"Bearer valid"}, nil, 204, 1}, {nil, []string{"valid"}, 204, 1},
		{[]string{"Bearer valid"}, []string{"valid"}, 400, 0}, {nil, []string{"valid", "valid"}, 400, 0},
		{nil, []string{""}, 401, 0}, {nil, []string{"expired"}, 401, 1}, {[]string{"Bearer invalid"}, nil, 401, 1},
	} {
		calls = 0
		r := httptest.NewRequest("GET", "/", nil)
		for _, v := range tc.bearer {
			r.Header.Add("Authorization", v)
		}
		for _, v := range tc.legacy {
			r.Header.Add("Access-Token", v)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		require.Equal(t, tc.status, w.Code, w.Body.String())
		require.Equal(t, tc.checks, calls)
	}
}
