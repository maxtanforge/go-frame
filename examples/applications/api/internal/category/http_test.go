package category

import (
	"context"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/maxtanforge/go-frame/auth/principal"
	"github.com/maxtanforge/go-frame/examples/applications/api/internal/category/domain"
	"github.com/maxtanforge/go-frame/http/httperror"
)

type captureRepository struct {
	calls        int
	offset, size int64
	entity       domain.Entity
	updates      int
	failure      error
	seen         context.Context
}

func (r *captureRepository) Find(ctx context.Context, _ domain.ID) (domain.Entity, error) {
	r.seen = ctx
	return r.entity, r.failure
}

func (r *captureRepository) Update(ctx context.Context, _ domain.ID, change func(*domain.Entity) error) (domain.Entity, error) {
	r.seen = ctx
	r.updates++
	if r.failure != nil {
		return domain.Entity{}, r.failure
	}
	next := r.entity
	if err := change(&next); err != nil {
		return domain.Entity{}, err
	}
	r.entity = next
	return next, nil
}

func serveCategory(t *testing.T, method, path, body string, repo *captureRepository, actor string) *httptest.ResponseRecorder {
	t.Helper()
	routes, err := testRoutes(repo)
	if err != nil {
		t.Fatal(err)
	}
	r := chi.NewRouter()
	for _, route := range routes {
		if route.Public {
			t.Fatal("route must be protected")
		}
		r.Method(route.Method, route.Path, route.Handler)
	}
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if actor != "" {
		req = req.WithContext(principal.IntoContext(req.Context(), principal.Principal{ID: actor, Issuer: "test"}))
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func fixture() *captureRepository {
	id, _ := domain.NewID(1)
	return &captureRepository{entity: domain.Entity{ID: id, Owner: "alice", Name: "old", Note: "kept", HasNote: true}}
}

func TestPatchMapping(t *testing.T) {
	for _, tc := range []struct {
		body, note string
		present    bool
	}{
		{`{"name":"new"}`, "kept", true}, {`{"note":null}`, "", false}, {`{"note":""}`, "", true}, {`{"note":"new"}`, "new", true},
	} {
		t.Run(tc.body, func(t *testing.T) {
			repo := fixture()
			w := serveCategory(t, "PATCH", "/categories/1", tc.body, repo, "alice")
			if w.Code != 200 || repo.entity.Note != tc.note || repo.entity.HasNote != tc.present {
				t.Fatalf("%d %s, %+v", w.Code, w.Body.String(), repo.entity)
			}
			if strings.Contains(w.Body.String(), "owner") || strings.Contains(w.Body.String(), "system") || strings.Contains(w.Body.String(), "parent") {
				t.Fatal("internal fields exposed")
			}
		})
	}
}

func TestTransportWhitelistAndCanonicalID(t *testing.T) {
	for _, tc := range []struct{ path, body string }{{"01", `{"note":"x"}`}, {"+1", `{"note":"x"}`}, {"0", `{"note":"x"}`}, {"9223372036854775808", `{"note":"x"}`}, {"1", `{"name":null}`}, {"1", `{"owner":"bob"}`}, {"1", `{"id":"2"}`}, {"1", `{"parent_id":"2"}`}} {
		repo := fixture()
		w := serveCategory(t, "PATCH", "/categories/"+tc.path, tc.body, repo, "alice")
		if w.Code != 400 || repo.updates != 0 {
			t.Fatalf("%s %s: %d %s", tc.path, tc.body, w.Code, w.Body.String())
		}
	}
}

func TestDetailAndPermission(t *testing.T) {
	repo := fixture()
	w := serveCategory(t, "GET", "/categories/1", "", repo, "alice")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"id":"1"`) {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	for _, tc := range []struct {
		actor  string
		status int
	}{{"", 401}, {"bob", 403}} {
		w = serveCategory(t, "PATCH", "/categories/1", `{"note":null}`, repo, tc.actor)
		if w.Code != tc.status {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
	}
}

func TestErrorMapping(t *testing.T) {
	for _, tc := range []struct {
		cause        error
		status, code int
		message      string
	}{
		{domain.ErrInvalid, 400, 40001, "invalid category input"}, {domain.ErrUnauthenticated, 401, 40101, "authentication required"}, {domain.ErrForbidden, 403, 40301, "category access denied"}, {domain.ErrImmutable, 409, 40901, "category cannot be modified"}, {domain.ErrNotFound, 404, 40401, "category not found"}, {errors.New("private database password"), 500, 50001, "internal server error"},
	} {
		t.Run(tc.message, func(t *testing.T) {
			cause := fmt.Errorf("wrapped: %w", tc.cause)
			mapped := httpError(cause)
			var out *httperror.Error
			if !errors.As(mapped, &out) || out.Status != tc.status || out.Code != tc.code || out.Message != tc.message || !errors.Is(mapped, tc.cause) {
				t.Fatalf("%+v", out)
			}
			repo := fixture()
			repo.failure = cause
			w := serveCategory(t, "GET", "/categories/1", "", repo, "alice")
			if w.Code != tc.status || strings.Contains(w.Body.String(), "wrapped:") || strings.Contains(w.Body.String(), "password") {
				t.Fatalf("%d %s", w.Code, w.Body.String())
			}
		})
	}
	if mapped := httpError(context.Canceled); !errors.Is(mapped, context.Canceled) {
		t.Fatal("cancellation transformed")
	}
}
