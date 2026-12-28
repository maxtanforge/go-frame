package category

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	auth "github.com/maxtanforge/go-frame/auth/http"
	"github.com/maxtanforge/go-frame/auth/principal"
	"github.com/maxtanforge/go-frame/examples/applications/api/internal/category/domain"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/telemetry/operation"
	operationhttp "github.com/maxtanforge/go-frame/telemetry/operation/http"
)

func (r *captureRepository) Create(_ context.Context, m domain.Entity, check func(string) error) (domain.Entity, error) {
	r.calls++
	if err := check("alice"); err != nil {
		return domain.Entity{}, err
	}
	r.entity = m
	return m, nil
}

func (r *captureRepository) List(_ context.Context, _ domain.ID, offset, size int64, check func(string) error) ([]domain.Entity, int64, error) {
	r.calls++
	r.offset, r.size = offset, size
	if err := check("alice"); err != nil {
		return nil, 0, err
	}
	if !r.entity.ID.Valid() {
		return nil, 0, nil
	}
	return []domain.Entity{r.entity}, 1, nil
}

func (r *captureRepository) Delete(_ context.Context, _ domain.ID, check func(domain.Entity) error) error {
	r.calls++
	if err := check(r.entity); err != nil {
		return err
	}
	r.entity = domain.Entity{}
	return nil
}

func TestCRUDThroughAuthenticatedRouter(t *testing.T) {
	repo := &captureRepository{}
	catalog, err := domain.NewCatalog(repo, func() (domain.ID, error) { return domain.NewID(42) })
	if err != nil {
		t.Fatal(err)
	}
	routes, err := CRUDRoutes(catalog)
	if err != nil {
		t.Fatal(err)
	}
	if len(routes) != 5 {
		t.Fatal(len(routes))
	}
	var events []operation.Event
	recorder, err := operationhttp.New(operation.SinkFunc(func(_ context.Context, e operation.Event) error { events = append(events, e); return nil }), operationhttp.Options{})
	if err != nil {
		t.Fatal(err)
	}
	r, err := router.NewAuthenticated(nil, router.AuthenticatedOptions{Router: router.Options{DisableHealthMount: true}, Routes: routes, Operations: recorder, Verifier: auth.VerifyFunc(func(_ context.Context, token string) (principal.Principal, error) {
		return principal.Principal{ID: token, Issuer: "test"}, nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	expectedPolicies := map[string]string{
		"GET /categories/{id}":            "category.detail/category",
		"PATCH /categories/{id}":          "category.patch/category",
		"DELETE /categories/{id}":         "category.delete/category",
		"POST /books/{bookId}/categories": "category.create/book",
		"GET /books/{bookId}/categories":  "category.list/book",
	}
	for _, p := range r.Policies() {
		key := p.Method + " " + p.Path
		want, declared := expectedPolicies[key]
		if p.Contract == nil || p.Contract.OperationID != p.Operation.Action || p.Public || !declared || p.Operation.Action+"/"+p.Operation.ResourceType != want {
			t.Fatalf("%+v", p)
		}
		delete(expectedPolicies, key)
	}
	if len(expectedPolicies) != 0 {
		t.Fatalf("missing policies: %v", expectedPolicies)
	}
	call := func(method, path, body, actor string, want int) map[string]any {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if actor != "" {
			req.Header.Set("Authorization", "Bearer "+actor)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), `"owner"`) || strings.Contains(w.Body.String(), `"system"`) || strings.Contains(w.Body.String(), `"parent_id"`) {
			t.Fatal(w.Body.String())
		}
		var out map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		data, _ := out["data"].(map[string]any)
		return data
	}
	for _, request := range []struct{ method, path, body string }{
		{"POST", "/books/7/categories", `{"name":"new"}`},
		{"GET", "/books/7/categories", ""},
		{"GET", "/categories/42", ""},
		{"PATCH", "/categories/42", `{"name":"new"}`},
		{"DELETE", "/categories/42", ""},
	} {
		call(request.method, request.path, request.body, "", 401)
	}
	if repo.calls != 0 || repo.updates != 0 {
		t.Fatal("unauthenticated request reached repository")
	}
	for _, tc := range []struct{ method, path, body string }{{"POST", "/books/01/categories", `{"name":"new"}`}, {"GET", "/books/7/categories?current=0", ""}, {"GET", "/books/7/categories?size=101", ""}, {"GET", "/books/7/categories?current=9223372036854775807", ""}, {"DELETE", "/categories/01", ""}} {
		before := repo.calls
		call(tc.method, tc.path, tc.body, "alice", 400)
		if repo.calls != before {
			t.Fatal("invalid request reached repository")
		}
	}
	call("POST", "/books/7/categories", `{"name":"new"}`, "bob", 403)
	data := call("POST", "/books/7/categories", `{"name":"new","owner":"bob","system":true}`, "alice", 200)
	if data["id"] != "42" || repo.entity.Owner != "alice" || repo.entity.System {
		t.Fatal(data)
	}
	e := events[len(events)-1]
	if e.ResourceType != "category" || e.ResourceID != "42" {
		t.Fatalf("%+v", e)
	}
	call("GET", "/categories/42", "", "alice", 200)
	call("GET", "/categories/42?ts=123", "", "alice", 200)
	call("GET", "/books/7/categories?ts=123", "", "alice", 200)
	call("PATCH", "/categories/42", `{"ts":123}`, "alice", 400)
	data = call("PATCH", "/categories/42", `{"note":"kept","id":"2","owner":"bob","system":true}`, "alice", 200)
	if data["id"] != "42" || repo.entity.Owner != "alice" || repo.entity.System {
		t.Fatal(data)
	}
	data = call("GET", "/books/7/categories", "", "alice", 200)
	if len(data) != 5 || data["current"] != float64(1) || data["size"] != float64(20) || data["total"] != float64(1) || data["pages"] != float64(1) || repo.offset != 0 || repo.size != 20 {
		t.Fatal(data)
	}
	call("GET", "/books/7/categories?current=2&size=1", "", "alice", 200)
	if repo.offset != 1 || repo.size != 1 {
		t.Fatal("paging lost")
	}
	call("GET", "/books/7/categories", "", "bob", 403)
	repo.entity.System = true
	call("DELETE", "/categories/42", "", "alice", 409)
	call("DELETE", "/categories/42", "", "bob", 403)
	repo.entity.System = false
	data = call("DELETE", "/categories/42", "", "alice", 200)
	if data["deleted"] != true {
		t.Fatal(data)
	}
	data = call("GET", "/books/7/categories", "", "alice", 200)
	if len(data["records"].([]any)) != 0 {
		t.Fatal(data)
	}
	if _, err := CRUDRoutes(nil); err == nil {
		t.Fatal("nil catalog accepted")
	}
}
