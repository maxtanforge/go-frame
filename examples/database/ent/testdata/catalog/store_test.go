package store_test

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"example.org/catalog/internal/ent"
	"example.org/catalog/internal/ent/product"
	"example.org/catalog/internal/products/domain"
	"example.org/catalog/internal/products/model"
	"example.org/catalog/internal/products/store"
	entdb "github.com/maxtanforge/go-frame/database/ent"
	"github.com/maxtanforge/go-frame/optional"
	"github.com/maxtanforge/go-frame/pagination"
	_ "modernc.org/sqlite"
)

func TestGeneratedStore(t *testing.T) {
	ctx := t.Context()
	pool, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "catalog.db"))
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(err)
	client := ent.NewClient(ent.Driver(entsql.OpenDB(dialect.SQLite, pool)))
	defer func() { must(client.Close()) }()
	_, err = pool.ExecContext(ctx, `CREATE TABLE products (id INTEGER PRIMARY KEY, name TEXT, status INTEGER, active BOOLEAN, note TEXT, secret TEXT, deleted_at DATETIME)`)
	must(err)
	repo, err := store.New(client)
	must(err)
	svc, err := domain.New(repo)
	must(err)
	name, note, status, active := "test", "note", domain.StatusValue(1), true
	cmd := domain.CreateCommand{Name: &name, Status: &status, Active: &active, Note: &note}
	id, err := svc.Create(ctx, cmd)
	must(err)
	if id != "1" {
		t.Fatal(id)
	}
	var patch model.PatchReq
	patch.Body.Status = optional.Field[domain.StatusValue]{Present: true, Value: 0}
	patch.Body.Active = optional.Field[bool]{Present: true, Value: false}
	patch.Body.Note = optional.Field[string]{Present: true, Null: true}
	must(svc.Patch(ctx, id, patch.ToPatch()))
	row, err := svc.Find(ctx, id)
	must(err)
	if row.Status != 0 || row.Active || row.Note != nil || row.Name != name {
		t.Fatal(row)
	}
	status = 9
	if _, err = svc.Create(ctx, cmd); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("accepted invalid enum", err)
	}
	w, err := pagination.NewWindow(1, 10, pagination.DefaultLimits())
	must(err)
	page, err := svc.List(ctx, w)
	must(err)
	if page.Total != 1 || len(page.Records) != 1 {
		t.Fatal(page)
	}
	failure := errors.New("second store failed")
	err = repo.WithTx(ctx, func(txStore *store.Store, txClient *ent.Client) error {
		if e := txStore.Delete(ctx, id); e != nil {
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
	_, err = svc.Find(ctx, id)
	must(err)
	// A maintenance context cannot physically delete live rows.
	n, err := client.Product.Delete().Exec(entdb.WithPurge(ctx))
	must(err)
	if n != 0 {
		t.Fatal(n)
	}
	must(svc.Delete(ctx, id))
	if err = svc.Delete(ctx, id); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal(err)
	}
	if _, err = svc.Find(ctx, id); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal(err)
	}
	archived, err := client.Product.Query().Only(entdb.WithDeleted(ctx))
	must(err)
	if archived.DeletedAt == nil {
		t.Fatal("missing archive timestamp")
	}
	status = 1
	_, err = svc.Create(ctx, cmd)
	must(err)
	n, err = client.Product.Delete().Where(product.NameEQ(name)).Exec(ctx)
	must(err)
	if n != 1 {
		t.Fatal(n)
	}
	n, err = client.Product.Delete().Where(product.IDEQ(1)).Exec(entdb.WithPurge(ctx))
	must(err)
	if n != 1 {
		t.Fatal(n)
	}
	n, err = client.Product.Query().Count(entdb.WithDeleted(ctx))
	must(err)
	if n != 1 {
		t.Fatal(n)
	}
}
