package catalog

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"example.org/catalog/internal/catalog/domain"
	"example.org/catalog/internal/catalog/store"
	"example.org/catalog/internal/ent"
	_ "modernc.org/sqlite"
)

func TestFieldPolicies(t *testing.T) {
	ctx := t.Context()
	pool, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "catalog.db"))
	if err != nil {
		t.Fatal(err)
	}
	var trace strings.Builder
	client := ent.NewClient(ent.Driver(entsql.OpenDB(dialect.SQLite, pool)), ent.Debug(), ent.Log(func(args ...any) { fmt.Fprintln(&trace, args...) }))
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	_, err = pool.ExecContext(ctx, `CREATE TABLE products (id INTEGER PRIMARY KEY, name TEXT, status INTEGER, active BOOLEAN, amount INTEGER, note TEXT, secret TEXT, deleted_at DATETIME)`)
	if err != nil {
		t.Fatal(err)
	}
	repo, err := store.New(client)
	if err != nil {
		t.Fatal(err)
	}
	svc, err := domain.New(repo)
	if err != nil {
		t.Fatal(err)
	}
	api := testRouter(t, svc)
	paths := map[string]string{}
	for _, p := range api.Policies() {
		if p.Contract != nil {
			paths[p.Contract.OperationID] = strings.ReplaceAll(p.Path, "{id}", "1")
		}
	}
	call := func(method, op, q, body string, want int) string {
		t.Helper()
		req := httptest.NewRequest(method, paths["catalog."+op]+q, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer test")
		w := httptest.NewRecorder()
		api.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: %d %s", op, q, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	call(http.MethodPost, "create", "", `{"name":"one","status":0,"active":false,"note":"detail-only"}`, 200)
	call(http.MethodPost, "create", "", `{"name":"two","status":1,"active":true}`, 200)
	call(http.MethodPost, "create", "", `{"name":"three","status":0,"active":true}`, 200)
	call(http.MethodPatch, "patch", "", `{"name":"forbidden"}`, 400)
	call(http.MethodGet, "list", "?status=9", "", 400)
	trace.Reset()
	body := call(http.MethodGet, "list", "?status=0&active=false", "", 200)
	var out struct {
		Data struct {
			Total   int
			Records []map[string]any
		}
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatal(err)
	}
	if out.Data.Total != 1 || len(out.Data.Records) != 1 || len(out.Data.Records[0]) != 4 || out.Data.Records[0]["name"] != "one" {
		t.Fatal(body)
	}
	queries := trace.String()
	if !strings.Contains(queries, "SELECT") || strings.Contains(queries, "note") || strings.Contains(queries, "secret") || strings.Contains(queries, "amount") {
		t.Fatal(queries)
	}
	if detail := call(http.MethodGet, "detail", "", "", 200); !strings.Contains(detail, `"note":"detail-only"`) {
		t.Fatal(detail)
	}
	call(http.MethodPatch, "patch", "", `{"note":null}`, 204)
	if detail := call(http.MethodGet, "detail", "", "", 200); !strings.Contains(detail, `"note":null`) {
		t.Fatal(detail)
	}
}
