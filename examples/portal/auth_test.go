package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	auth "github.com/maxtanforge/go-frame/auth/http"
	"github.com/maxtanforge/go-frame/auth/principal"
	"github.com/maxtanforge/go-frame/auth/token"
	"github.com/maxtanforge/go-frame/http/openapi"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/stretchr/testify/require"
)

func TestMessagePolicies(t *testing.T) {
	calls, resolutions := 0, 0
	verify := auth.VerifyFunc(func(_ context.Context, raw string) (principal.Principal, error) {
		calls++
		switch raw {
		case "expired":
			return principal.Principal{}, token.ErrExpired
		case "malformed":
			return principal.Principal{}, nil
		case "admin", "member", "removed", "offline":
			return principal.Principal{ID: raw, Issuer: "accounts", TokenID: "session"}, nil
		default:
			return principal.Principal{}, principal.ErrUnauthenticated
		}
	})
	resolve := func(_ context.Context, p principal.Principal) (account, error) {
		resolutions++
		require.Equal(t, "session", p.TokenID)
		if p.ID == "removed" {
			return account{}, principal.ErrUnauthenticated
		}
		if p.ID == "offline" {
			return account{}, errors.New("private backend error")
		}
		return account{ID: p.ID, Admin: p.ID == "admin"}, nil
	}
	var events []respond.ErrorEvent
	api, err := messageAPI(slog.New(slog.DiscardHandler), verify, resolve, func(_ context.Context, ev respond.ErrorEvent) {
		events = append(events, ev)
	})
	require.NoError(t, err)
	opts := openapi.Options{Title: "Messages", Version: "1", OperationIDs: []string{"message.send", "message.callback"}, BearerAuth: true, APIKeyHeader: "Access-Token", ErrorEnvelope: true}
	doc, err := openapi.Generate(api, opts)
	require.NoError(t, err)
	require.Equal(t, 1, strings.Count(string(doc), `"security":`))
	require.Contains(t, string(doc), `"security":[{"bearerAuth":[]},{"apiKeyAuth":[]}]`)
	require.Contains(t, string(doc), `"name":"Access-Token"`)
	require.Contains(t, string(doc), `"401":`)
	require.Contains(t, string(doc), `"403":`)
	require.Contains(t, string(doc), `"$ref":"#/components/schemas/Error"`)
	require.Contains(t, string(doc), `"success":{"const":false,"type":"boolean"}`)
	opts.OperationIDs = []string{"message.callback"}
	doc, err = openapi.Generate(api, opts)
	require.NoError(t, err)
	require.NotContains(t, string(doc), "securitySchemes")
	for _, name := range []string{"Bad Header", "X-Key\r\n", "authorization"} {
		opts.APIKeyHeader = name
		_, err = openapi.Generate(api, opts)
		require.Error(t, err)
	}
	for _, tc := range []struct {
		path                  string
		credentials           []string
		status, checks, loads int
		message               string
	}{
		{"send", nil, 401, 0, 0, "凭证无效"},
		{"send", []string{"Bearer admin", "Bearer member"}, 401, 0, 0, "凭证无效"},
		{"send", []string{"Bearer expired"}, 401, 1, 0, "凭证已过期"},
		{"send", []string{"Bearer member"}, 403, 1, 1, "没有发送权限"},
		{"send", []string{"Bearer malformed"}, 401, 1, 0, "凭证无效"},
		{"send", []string{"Bearer removed"}, 401, 1, 1, "凭证无效"},
		{"send", []string{"Bearer offline"}, 500, 1, 1, ""},
		{"send", []string{"Bearer admin"}, 200, 1, 1, ""},
		{"callback", nil, 200, 0, 0, ""},
	} {
		calls, resolutions = 0, 0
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
		require.Equal(t, tc.loads, resolutions)
		if tc.message != "" {
			require.Contains(t, w.Body.String(), tc.message)
		}
		require.NotContains(t, w.Body.String(), "private backend error")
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
