package auth

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/maxtanforge/go-frame/auth/principal"
	"github.com/maxtanforge/go-frame/http/httperror"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/internal/requestmeta"
)

// ErrMissing is the only extraction error Optional permits.
var ErrMissing = errors.Join(principal.ErrUnauthenticated, errors.New("auth: missing credentials"))

// Bearer accepts exactly one bounded Authorization header.
func Bearer(r *http.Request) (string, error) {
	values := r.Header.Values("Authorization")
	if len(values) == 0 {
		return "", ErrMissing
	}
	if len(values) != 1 || len(values[0]) > 16391 {
		return "", principal.ErrUnauthenticated
	}
	scheme, raw, ok := strings.Cut(values[0], " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || raw == "" || strings.ContainsAny(raw, " \t\r\n,") {
		return "", principal.ErrUnauthenticated
	}
	return raw, nil
}

// Result keeps the application identity unpublished until the actor is validated.
type Result struct {
	actor   principal.Principal
	publish func(context.Context) context.Context
}

// AuthenticateFunc verifies credentials and prepares an identity snapshot.
type AuthenticateFunc func(context.Context, string) (Result, error)
type identityKey[T any] struct{}
type snapshot[T any] struct{ value T }

// WithIdentity adapts one credential check and a pure actor projection.
func WithIdentity[T any](verify func(context.Context, string) (T, error), actor func(T) principal.Principal) AuthenticateFunc {
	if verify == nil || actor == nil {
		return nil
	}
	return func(ctx context.Context, raw string) (Result, error) {
		id, err := verify(ctx, raw)
		if err != nil {
			return Result{}, err
		}
		return Result{actor: actor(id), publish: func(ctx context.Context) context.Context {
			return context.WithValue(ctx, identityKey[T]{}, snapshot[T]{id})
		}}, nil
	}
}

// Identity reads a verified request-scoped business snapshot of the exact type.
func Identity[T any](ctx context.Context) (T, bool) {
	if ctx == nil {
		var zero T
		return zero, false
	}
	id, ok := ctx.Value(identityKey[T]{}).(snapshot[T])
	return id.value, ok
}

// AccessRequest describes a single matched resource, never a user principal.
type AccessRequest struct {
	Endpoint
	Params map[string]string
	Query  url.Values
}

// AccessFunc checks one matched resource without creating an actor.
type AccessFunc func(context.Context, AccessRequest) error

// Resource verifies a matched resource instead of a bearer token.
func Resource(e Endpoint, check AccessFunc) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			params, overflow := requestmeta.Params(r.Context())
			query, err := url.ParseQuery(r.URL.RawQuery)
			if check == nil || r.Method != e.Method || r.URL.RawPath != "" || !canonical(r.URL.Path) || overflow || err != nil {
				respond.WriteError(w, r, &httperror.Error{Status: 400, Message: "Invalid resource request"})
				return
			}
			for _, v := range query {
				if len(v) != 1 {
					respond.WriteError(w, r, &httperror.Error{Status: 400, Message: "Invalid resource request"})
					return
				}
			}
			if err := check(r.Context(), AccessRequest{Endpoint: e, Params: params, Query: query}); err != nil {
				respond.WriteError(w, r, err)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
