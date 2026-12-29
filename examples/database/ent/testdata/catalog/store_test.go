package products

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	catalogstore "example.org/catalog/internal/catalog/store"
	"example.org/catalog/internal/ent"
	"example.org/catalog/internal/ent/product"
	"example.org/catalog/internal/products/domain"
	"example.org/catalog/internal/products/model"
	"example.org/catalog/internal/products/store"
	entdb "github.com/maxtanforge/go-frame/database/ent"
	"github.com/maxtanforge/go-frame/http/openapi"
	"github.com/maxtanforge/go-frame/optional"
	"github.com/maxtanforge/go-frame/pagination"
	_ "modernc.org/sqlite"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func newCatalog(t *testing.T) (*ent.Client, *store.Store, *domain.Service) {
	t.Helper()
	ctx := t.Context()
	pool, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "catalog.db"))
	must(t, err)
	client := ent.NewClient(ent.Driver(entsql.OpenDB(dialect.SQLite, pool)))
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	_, err = pool.ExecContext(ctx, `CREATE TABLE products (id INTEGER PRIMARY KEY, name TEXT, status INTEGER, active BOOLEAN, amount INTEGER, note TEXT, secret TEXT, deleted_at DATETIME)`)
	must(t, err)
	// Match MySQL's default affected-row count for a no-op update.
	_, err = pool.ExecContext(ctx, `CREATE TRIGGER unchanged_product BEFORE UPDATE ON products
		WHEN NEW.name IS OLD.name AND NEW.status IS OLD.status AND NEW.active IS OLD.active
		AND NEW.amount IS OLD.amount AND NEW.note IS OLD.note AND NEW.deleted_at IS OLD.deleted_at
		BEGIN SELECT RAISE(IGNORE); END`)
	must(t, err)
	repo, err := store.New(client)
	must(t, err)
	svc, err := domain.New(repo)
	must(t, err)
	return client, repo, svc
}

func TestGeneratedStore(t *testing.T) {
	ctx := t.Context()
	client, repo, svc := newCatalog(t)
	name, note, status, active := "test", "note", domain.StatusValue(1), true
	cmd := domain.CreateCommand{Name: &name, Status: &status, Active: &active, Note: &note}
	id, err := svc.Create(ctx, cmd)
	must(t, err)
	if id != "1" {
		t.Fatal(id)
	}
	var patch model.PatchReq
	patch.Body.Status = optional.Field[domain.StatusValue]{Present: true, Value: 0}
	patch.Body.Active = optional.Field[bool]{Present: true, Value: false}
	patch.Body.Note = optional.Field[string]{Present: true, Null: true}
	must(t, svc.Patch(ctx, id, patch.ToPatch()))
	// Replaying the same values succeeds even when the database reports zero changes.
	must(t, svc.Patch(ctx, id, patch.ToPatch()))
	if err = svc.Patch(ctx, "999", patch.ToPatch()); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("patch missing product", err)
	}
	row, err := svc.Find(ctx, id)
	must(t, err)
	if row.Status != 0 || row.Active || row.Note != nil || row.Name != name {
		t.Fatal(row)
	}
	status = 9
	if _, err = svc.Create(ctx, cmd); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("accepted invalid enum", err)
	}
	w, err := pagination.NewWindow(1, 10, pagination.DefaultLimits())
	must(t, err)
	page, err := svc.List(ctx, w)
	must(t, err)
	if page.Total != 1 || len(page.Records) != 1 {
		t.Fatal(page)
	}
	hooks, interceptors := len(client.Product.Hooks()), len(client.Product.Interceptors())
	failure := errors.New("second store failed")
	err = repo.WithTx(ctx, func(txStore *store.Store, txClient *ent.Client) error {
		if e := txStore.Patch(ctx, id, patch.ToPatch()); e != nil {
			return e
		}
		second, bindErr := catalogstore.BindTx(txClient)
		if bindErr != nil {
			return bindErr
		}
		if e := second.Delete(ctx, id); e != nil {
			return e
		}
		n, e := txClient.Product.Query().Count(ctx)
		if e != nil {
			return e
		}
		if n != 0 {
			return errors.New("delete escaped transaction")
		}
		return failure
	})
	if !errors.Is(err, failure) {
		t.Fatal(err)
	}
	if len(client.Product.Hooks()) != hooks || len(client.Product.Interceptors()) != interceptors {
		t.Fatal("binding a second store registered root hooks")
	}
	_, err = svc.Find(ctx, id)
	must(t, err)
	// A maintenance context cannot physically delete live rows.
	n, err := client.Product.Delete().Exec(entdb.WithPurge(ctx))
	must(t, err)
	if n != 0 {
		t.Fatal(n)
	}
	must(t, svc.Delete(ctx, id))
	patch.Body.Active.Value = true
	if err = svc.Patch(entdb.WithDeleted(ctx), id, patch.ToPatch()); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("patch archived product", err)
	}
	if err = svc.Delete(ctx, id); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal(err)
	}
	if _, err = svc.Find(ctx, id); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal(err)
	}
	archived, err := client.Product.Query().Only(entdb.WithDeleted(ctx))
	must(t, err)
	if archived.DeletedAt == nil || archived.Active {
		t.Fatal("unexpected archived product", archived)
	}
	status = 1
	_, err = svc.Create(ctx, cmd)
	must(t, err)
	n, err = client.Product.Delete().Where(product.NameEQ(name)).Exec(ctx)
	must(t, err)
	if n != 1 {
		t.Fatal(n)
	}
	n, err = client.Product.Delete().Where(product.IDEQ(1)).Exec(entdb.WithPurge(ctx))
	must(t, err)
	if n != 1 {
		t.Fatal(n)
	}
	n, err = client.Product.Query().Count(entdb.WithDeleted(ctx))
	must(t, err)
	if n != 1 {
		t.Fatal(n)
	}
}

func TestStringEncodedAmount(t *testing.T) {
	_, _, svc := newCatalog(t)
	api := testRouter(t, svc)
	paths := map[string]string{}
	for _, p := range api.Policies() {
		if p.Contract != nil {
			paths[p.Contract.OperationID] = p.Path
		}
	}
	call := func(method, op, body string, want int) []byte {
		t.Helper()
		r := httptest.NewRequest(method, strings.ReplaceAll(paths["products."+op], "{id}", "1"), strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer test")
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s: got %d, want %d: %s", op, w.Code, want, w.Body)
		}
		return w.Body.Bytes()
	}
	check := func(want string) {
		t.Helper()
		var res struct {
			Data struct {
				Amount json.RawMessage `json:"amount"`
			} `json:"data"`
		}
		if err := json.Unmarshal(call(http.MethodGet, "detail", "", 200), &res); err != nil {
			t.Fatal(err)
		}
		if string(res.Data.Amount) != want {
			t.Fatalf("amount: got %s, want %s", res.Data.Amount, want)
		}
	}
	call(http.MethodPost, "create", `{"name":"item","status":1,"active":true,"amount":42}`, 400)
	call(http.MethodPost, "create", `{"name":"item","status":1,"active":true,"amount":"9007199254740993"}`, 200)
	check(`"9007199254740993"`)
	call(http.MethodPatch, "patch", `{"amount":0}`, 400)
	call(http.MethodPatch, "patch", `{"active":false}`, 204)
	check(`"9007199254740993"`)
	call(http.MethodPatch, "patch", `{"amount":"0"}`, 204)
	check(`"0"`)
	for range 2 {
		call(http.MethodPatch, "patch", `{"amount":null}`, 204)
	}
	check("null")

	spec, err := openapi.Generate(api, openapi.Options{
		Title: "Products", Version: "1", StrictResponses: true,
		OperationIDs: []string{"products.create", "products.patch", "products.detail"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err = json.Unmarshal(spec, &doc); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		op, method string
		nullable   bool
	}{{"create", "post", false}, {"patch", "patch", true}, {"detail", "get", true}} {
		path := paths["products."+tc.op]
		keys := []string{"paths", path, tc.method}
		if tc.op == "detail" {
			keys = append(keys, "responses", "200", "content", "application/json", "schema", "properties", "data")
		} else {
			keys = append(keys, "requestBody", "content", "application/json", "schema")
		}
		schema := doc
		for _, key := range append(keys, "properties", "amount") {
			schema, _ = schema[key].(map[string]any)
		}
		got, err := json.Marshal(schema)
		if err != nil {
			t.Fatal(err)
		}
		want := `{"type":"string"}`
		if tc.nullable {
			want = `{"anyOf":[{"type":"string"},{"type":"null"}]}`
		}
		if string(got) != want {
			t.Errorf("%s amount schema: got %s, want %s", tc.op, got, want)
		}
	}
}
