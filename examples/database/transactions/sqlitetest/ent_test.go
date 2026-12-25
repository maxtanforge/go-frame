package sqlitetest_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	entdb "github.com/maxtanforge/go-frame/database/ent"
	generated "github.com/maxtanforge/go-frame/examples/database/ent/ent"
	"modernc.org/sqlite"
)

// A root client can acquire another connection and commit independently.
// Delete through the wrong client *before* the transaction obtains a write lock.
func TestEntTransactionClientBoundary(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	pool := sql.OpenDB(connector{&sqlite.Driver{}, filepath.Join(t.TempDir(), "ent.db")})
	pool.SetMaxOpenConns(3)
	client := generated.NewClient(generated.Driver(entsql.OpenDB(dialect.SQLite, pool)))
	defer func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	}()
	reader, err := pool.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := reader.Close(); err != nil {
			t.Error(err)
		}
	}()
	for _, statement := range []string{"CREATE TABLE products(id INTEGER PRIMARY KEY)", "INSERT INTO products(id) VALUES (1),(2)"} {
		if _, err := reader.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	failed := errors.New("later module failed")
	err = entdb.WithTx(ctx, client.Tx, func(tx *generated.Tx) error {
		if err := client.Product.DeleteOneID(1).Exec(ctx); err != nil {
			return err
		}
		if err := tx.Client().Product.DeleteOneID(2).Exec(ctx); err != nil {
			return err
		}
		return failed
	})
	if !errors.Is(err, failed) {
		t.Fatalf("expected forced rollback, got %v", err)
	}
	var count, id int
	if err := reader.QueryRowContext(ctx, "SELECT count(*),min(id) FROM products").Scan(&count, &id); err != nil {
		t.Fatal(err)
	}
	if count != 1 || id != 2 {
		t.Fatalf("root delete must persist, transaction delete must roll back: count=%d id=%d", count, id)
	}
}

// deleteAndRefresh returns the committed IDs independently of refresh errors.
// Callers can retry just the refresh. Durable work belongs in the transaction.
func deleteAndRefresh(ctx context.Context, client *generated.Client, ids []int64, refresh func(context.Context, []int64) error) ([]int64, error) {
	if len(ids) == 0 || refresh == nil {
		return nil, errors.New("products and refresh required")
	}
	committed, err := entdb.WithTxResult(ctx, client.Tx, func(tx *generated.Tx) ([]int64, error) {
		products := tx.Client().Product
		for _, id := range ids {
			if err := products.DeleteOneID(id).Exec(ctx); err != nil {
				return nil, err
			}
		}
		return slices.Clone(ids), nil
	})
	if err != nil {
		return nil, err
	}
	return committed, refresh(ctx, slices.Clone(committed))
}

func TestEntRefreshAfterCommit(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	pool := sql.OpenDB(connector{&sqlite.Driver{}, filepath.Join(t.TempDir(), "refresh.db")})
	pool.SetMaxOpenConns(2)
	client := generated.NewClient(generated.Driver(entsql.OpenDB(dialect.SQLite, pool)))
	defer func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	}()
	reader, err := pool.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := reader.Close(); err != nil {
			t.Error(err)
		}
	}()
	for _, stmt := range []string{"CREATE TABLE products(id INTEGER PRIMARY KEY)", "INSERT INTO products(id) VALUES(1),(2)"} {
		if _, err := reader.ExecContext(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	checkCount := func(want int) {
		t.Helper()
		var count int
		if err := reader.QueryRowContext(ctx, "SELECT COUNT(*) FROM products").Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != want {
			t.Fatalf("independent reader saw %d rows, want %d", count, want)
		}
	}
	unavailable := errors.New("refresh unavailable")
	calls := 0
	refresh := func(_ context.Context, ids []int64) error {
		calls++
		checkCount(0)
		ids[0] = 999
		return unavailable
	}
	ids, err := deleteAndRefresh(ctx, client, []int64{1, 99}, refresh)
	if err == nil || ids != nil || calls != 0 {
		t.Fatalf("failed delete must roll back: %v %v %d", ids, err, calls)
	}
	checkCount(2)
	ids, err = deleteAndRefresh(ctx, client, []int64{1, 2}, refresh)
	if !errors.Is(err, unavailable) || !slices.Equal(ids, []int64{1, 2}) || calls != 1 {
		t.Fatalf("lost commit outcome: %v %v %d", ids, err, calls)
	}
	checkCount(0)
}
