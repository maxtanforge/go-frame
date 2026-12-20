package router_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	auth "github.com/maxtanforge/go-frame/auth/http"
	"github.com/maxtanforge/go-frame/http/httperror"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/stretchr/testify/require"
)

func TestPhaseShortCircuit(t *testing.T) {
	for _, tc := range []struct {
		stop   router.Phase
		auth   bool
		status int
		want   []router.Phase
	}{
		{router.Response, true, 429, []router.Phase{router.Response}},
		{router.Matched, true, 429, []router.Phase{router.Response, router.Matched}},
		{0, false, 401, []router.Phase{router.Response, router.Matched}},
		{router.AuthenticatedPhase, true, 429, []router.Phase{router.Response, router.Matched, router.AuthenticatedPhase}},
		{router.BeforeHandler, true, 429, []router.Phase{router.Response, router.Matched, router.AuthenticatedPhase, router.BeforeHandler}},
	} {
		var entered []router.Phase
		var events []respond.ErrorEvent
		var wrappers []router.Middleware
		for i, phase := range []router.Phase{router.Response, router.Matched, router.AuthenticatedPhase, router.BeforeHandler} {
			wrappers = append(wrappers, router.Middleware{Name: []string{"response", "matched", "identity", "before"}[i], Phase: phase, Wrap: func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					entered = append(entered, phase)
					if phase == tc.stop {
						respond.WriteError(w, r, &httperror.Error{Status: 429, Message: "slow down"})
						return
					}
					next.ServeHTTP(w, r)
				})
			}})
		}
		api, err := router.NewAuthenticated(quietLogger(), router.AuthenticatedOptions{
			Verifier: auth.VerifyFunc(actorVerifier),
			Router:   router.Options{DisableHealthMount: true, Errors: &respond.ErrorPolicy{OnError: func(_ context.Context, event respond.ErrorEvent) { events = append(events, event) }}},
			Routes:   []router.Route{{Method: "GET", Path: "/private", Middleware: wrappers, Handler: http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("unexpected handler") })}},
		})
		require.NoError(t, err)
		r := httptest.NewRequest("GET", "/private", nil)
		if tc.auth {
			r.Header.Set("Authorization", "Bearer ok")
		}
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		require.Equal(t, tc.status, w.Code)
		require.Equal(t, tc.want, entered)
		require.Len(t, events, 1)
		require.Equal(t, tc.status, events[0].Status)
	}
}
