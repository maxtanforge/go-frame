package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/maxtanforge/go-frame/http/router"
	"github.com/stretchr/testify/require"
)

func TestMethodScopeAndOrder(t *testing.T) {
	var order []string
	observe := func(name string) func(http.Handler) http.Handler {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				order = append(order, name)
				next.ServeHTTP(w, r)
			})
		}
	}
	locked := true
	g, err := Group(observe("trace"), observe("audit"), func() bool { return locked })
	require.NoError(t, err)
	api, err := router.NewDeclared(nil, router.DeclaredOptions{Groups: []router.Group{g}})
	require.NoError(t, err)
	for _, tc := range []struct {
		method, path, body string
		lock               bool
		status             int
	}{
		{"GET", "list", "", true, 200}, {"POST", "create", "{", true, 503}, {"POST", "create", "{", false, 400}, {"POST", "create", `{"name":"one"}`, false, 200},
	} {
		locked = tc.lock
		order = nil
		r := httptest.NewRequest(tc.method, "/items/v1/"+tc.path, strings.NewReader(tc.body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		require.Equal(t, tc.status, w.Code, w.Body.String())
		require.Equal(t, []string{"trace", "audit"}, order)
	}
	_, err = Group(nil, observe("audit"), nil)
	require.Error(t, err)
}
