package authenticated

import (
	"log/slog"
	"net/http"

	"github.com/maxtanforge/go-frame/auth/http"
	"github.com/maxtanforge/go-frame/auth/principal"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/http/router"
)

// NewOpenHandler wires the auth guard's plain middleware on a framework router,
// for a surface that serves anonymous and authenticated callers alike. Optional
// admits everyone and publishes the principal only when a valid token is
// present; Middleware rejects a request without one.
func NewOpenHandler(lg *slog.Logger, verifier auth.Verifier) (http.Handler, error) {
	guard, err := auth.New(verifier, auth.Options{})
	if err != nil {
		return nil, err
	}
	r := router.New(lg, router.Options{})
	r.With(guard.Middleware).Get("/private", respond.Adapter(func(_ http.ResponseWriter, r *http.Request) (any, error) {
		p, err := principal.Require(r.Context())
		if err != nil {
			return nil, err
		}
		return map[string]string{"id": p.ID}, nil
	}))
	r.With(guard.Optional).Get("/whoami", respond.Adapter(func(_ http.ResponseWriter, r *http.Request) (any, error) {
		p, ok := principal.FromContext(r.Context())
		return struct {
			Authenticated bool   `json:"authenticated"`
			ID            string `json:"id,omitempty"`
		}{ok, p.ID}, nil
	}))
	return r, nil
}

// LogCatalog writes the startup route catalog once, so a deployment can review
// which endpoints are public before traffic arrives. Routes registered after
// construction are not part of it.
func LogCatalog(lg *slog.Logger, h *router.Authenticated) {
	for _, policy := range h.Policies() {
		lg.Info("route declared", "method", policy.Method, "path", policy.Path, "public", policy.Public, "action", policy.Operation.Action)
	}
}
