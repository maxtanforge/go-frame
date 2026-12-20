package main

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	auth "github.com/maxtanforge/go-frame/auth/http"
	"github.com/maxtanforge/go-frame/auth/principal"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/stretchr/testify/require"
)

func TestMessagePolicies(t *testing.T) {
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
	var events []respond.ErrorEvent
	api, err := messageAPI(slog.New(slog.DiscardHandler), verify, func(_ context.Context, ev respond.ErrorEvent) {
		events = append(events, ev)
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
				require.ErrorIs(t, events[0].Err, errForbidden)
				require.Equal(t, 40301, events[0].Code)
				require.NotContains(t, w.Body.String(), errForbidden.Error())
			}
		} else {
			require.Empty(t, events)
		}
	}
}

func TestPortalCredentialSources(t *testing.T) {
	calls := 0
	h, err := optionalPage(auth.VerifyFunc(func(_ context.Context, raw string) (principal.Principal, error) {
		calls++
		if raw != "valid" {
			return principal.Principal{}, principal.ErrUnauthenticated
		}
		return principal.Principal{ID: "1", Issuer: "accounts"}, nil
	}), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }))
	require.NoError(t, err)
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
