package respond_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/maxtanforge/go-frame/auth/http"
	"github.com/maxtanforge/go-frame/auth/principal"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/stretchr/testify/require"
)

func TestEnvelopeMessagePolicy(t *testing.T) {
	p := respond.ErrorPolicy{Messages: respond.Messages{Success: "Done", Internal: "Service unavailable"}}
	for _, tc := range []struct {
		err  error
		want string
	}{{nil, "Done"}, {errors.New("private"), "Service unavailable"}} {
		w := httptest.NewRecorder()
		p.Wrap(respond.Adapter(func(http.ResponseWriter, *http.Request) (any, error) { return nil, tc.err })).ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
		require.Contains(t, w.Body.String(), tc.want)
		require.NotContains(t, w.Body.String(), "private")
	}
}

func TestAuthenticationUsesPolicyUnlessExplicitlyOverridden(t *testing.T) {
	verify := auth.VerifyFunc(func(context.Context, string) (principal.Principal, error) {
		return principal.Principal{}, principal.ErrUnauthenticated
	})
	for _, tc := range []struct {
		policy, custom, want string
	}{
		{"", "", "Unauthorized"},
		{"Sign in first", "", "Sign in first"},
		{"Sign in first", "Session expired", "Session expired"},
	} {
		a, err := auth.New(verify, auth.Options{Unauthorized: func(error) (int, string) {
			return 40101, tc.custom
		}})
		require.NoError(t, err)
		p := respond.ErrorPolicy{Messages: respond.Messages{Unauthorized: tc.policy}}
		w := httptest.NewRecorder()
		p.Wrap(a.Optional(http.NotFoundHandler())).ServeHTTP(w, invalidCredentialRequest())
		require.Equal(t, http.StatusUnauthorized, w.Code)
		require.Equal(t, "Bearer", w.Header().Get("WWW-Authenticate"))
		require.Contains(t, w.Body.String(), tc.want)
		require.Contains(t, w.Body.String(), "40101")
	}
}

func invalidCredentialRequest() *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("Authorization", "Bearer example")
	return r
}
