package category

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	auth "github.com/maxtanforge/go-frame/auth/http"
	"github.com/maxtanforge/go-frame/auth/principal"
	"github.com/maxtanforge/go-frame/examples/applications/api/internal/category/domain"

	"github.com/maxtanforge/go-frame/http/router"
	"github.com/stretchr/testify/require"
)

func testRoutes(repo *captureRepository) ([]router.Route, error) {
	catalog, err := domain.NewCatalog(repo, func() (domain.ID, error) { return domain.NewID(42) })
	if err != nil {
		return nil, err
	}
	return CRUDRoutes(catalog)
}

func TestCategoryRequestContract(t *testing.T) {
	for _, tc := range []struct {
		name, method, path, body, actor string
		status                          int
	}{
		{"detail", "GET", "/categories/1", "", "alice", 200},
		{"large ID", "GET", "/categories/9223372036854775807", "", "alice", 200},
		{"omitted", "PATCH", "/categories/1", `{"name":"new"}`, "alice", 200},
		{"clear", "PATCH", "/categories/1", `{"note":null}`, "alice", 200},
		{"empty", "PATCH", "/categories/1", `{"note":""}`, "alice", 200},
		{"value", "PATCH", "/categories/1", `{"note":"new"}`, "alice", 200},
		{"invalid ID", "GET", "/categories/01", "", "alice", 400},
		{"nonnullable", "PATCH", "/categories/1", `{"name":null}`, "alice", 400},
		{"private field", "PATCH", "/categories/1", `{"owner":"bob"}`, "alice", 400},
		{"protected", "GET", "/categories/1", "", "", 401},
		{"permission", "PATCH", "/categories/1", `{"note":null}`, "bob", 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := fixture()
			if tc.name == "large ID" {
				repo.entity.ID, _ = domain.ParseID("9223372036854775807")
			}
			routes, err := testRoutes(repo)
			require.NoError(t, err)
			r, err := router.NewAuthenticated(nil, router.AuthenticatedOptions{
				Router: router.Options{DisableHealthMount: true}, Routes: routes,
				Verifier: auth.VerifyFunc(func(context.Context, string) (principal.Principal, error) {
					return principal.Principal{ID: tc.actor, Issuer: "test"}, nil
				}),
			})
			require.NoError(t, err)
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			if tc.actor != "" {
				req.Header.Set("Authorization", "Bearer test")
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			require.Equal(t, tc.status, w.Code, w.Body.String())
			var envelope map[string]any
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &envelope))
			require.NotEmpty(t, envelope["traceId"])
			require.NotZero(t, envelope["timestamp"])
			require.Equal(t, tc.status == http.StatusOK, envelope["success"])
			require.NotContains(t, w.Body.String(), `"owner"`)
			require.NotContains(t, w.Body.String(), `"system"`)
			if tc.status == http.StatusBadRequest || tc.status == http.StatusUnauthorized {
				require.Zero(t, repo.updates)
			}
		})
	}
}

func TestCategoryInternalErrorStaysPrivate(t *testing.T) {
	repo := fixture()
	repo.failure = errors.New("private database password")
	routes, err := testRoutes(repo)
	require.NoError(t, err)
	req := httptest.NewRequest("GET", "/categories/1", nil)
	req = req.WithContext(principal.IntoContext(req.Context(), principal.Principal{ID: "alice", Issuer: "test"}))
	w := httptest.NewRecorder()
	r := chi.NewRouter()
	for _, route := range routes {
		r.Method(route.Method, route.Path, route.Handler)
	}
	r.ServeHTTP(w, req)
	require.Equal(t, 500, w.Code)
	require.NotContains(t, w.Body.String(), "password")
}
