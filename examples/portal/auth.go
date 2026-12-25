package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	auth "github.com/maxtanforge/go-frame/auth/http"
	"github.com/maxtanforge/go-frame/auth/principal"
	"github.com/maxtanforge/go-frame/auth/token"
	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/httperror"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/http/router"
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

var errForbidden = errors.New("administrator required")

// The caller supplies the account verifier and error observer. The example
// server does not expose these endpoints without an account backend.
func messageAPI(log *slog.Logger, verifier auth.Verifier, resolve func(context.Context, principal.Principal) (account, error), observe func(context.Context, respond.ErrorEvent)) (*router.Authenticated, error) {
	admin := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			actor, ok := auth.Identity[account](r.Context())
			if !ok || !actor.Admin {
				respond.WriteError(w, r, errForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
	root := endpoint.NewGroup("/messages")
	if err := root.With(admin).RequireAuth().Bind(func(ctx context.Context, _ *sendReq) (string, error) {
		actor, err := principal.Require(ctx)
		return actor.ID, err
	}); err != nil {
		return nil, err
	}
	if err := root.Public().Bind(func(context.Context, *callbackReq) (string, error) { return "received", nil }); err != nil {
		return nil, err
	}
	group, err := root.Build()
	if err != nil {
		return nil, err
	}
	policy := &respond.ErrorPolicy{
		MapError: func(err error) error {
			if errors.Is(err, errForbidden) {
				return &httperror.Error{Status: 403, Code: 40301, Message: "没有发送权限"}
			}
			return err
		},
		OnError: observe,
	}
	return router.NewAuthenticated(log, router.AuthenticatedOptions{
		Router:       router.Options{Errors: policy, DisableHealthMount: true},
		Groups:       []router.Group{group},
		Extract:      portalToken,
		Authenticate: auth.ResolveIdentity(verifier, resolve),
		Unauthorized: func(err error) (int, string) {
			if errors.Is(err, token.ErrExpired) {
				return 401, "凭证已过期"
			}
			return 401, "凭证无效"
		},
	})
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

// An optional identity is only appropriate for pages which allow guests.
func optionalPage(v auth.Verifier, page http.Handler) (http.Handler, error) {
	a, err := auth.New(v, auth.Options{Extract: portalToken})
	if err != nil {
		return nil, err
	}
	return a.Optional(page), nil
}
