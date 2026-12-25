package sqlitetest_test

import (
	"context"
	"database/sql/driver"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/maxtanforge/go-frame/database"
	checkout "github.com/maxtanforge/go-frame/examples/database/transactions"
	"github.com/maxtanforge/go-frame/examples/database/transactions/internal/orders"
	"modernc.org/sqlite"
)

type connector struct {
	d   driver.Driver
	dsn string
}

func (c connector) Driver() driver.Driver { return c.d }
func (c connector) Connect(ctx context.Context) (driver.Conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return c.d.Open(c.dsn)
}

func TestCheckoutAtomicity(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	db, err := database.Open(connector{&sqlite.Driver{}, filepath.Join(t.TempDir(), "checkout.db") + "?_pragma=busy_timeout(5000)"}, database.Options{MaxOpenConns: 3})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	// Keep a separate physical connection pinned for all external observations.
	reader, err := db.SQLDB().Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Close() }()
	for _, stmt := range []string{
		"CREATE TABLE orders(id TEXT PRIMARY KEY,active INTEGER NOT NULL)",
		"CREATE TABLE outbox(event_id TEXT NOT NULL,target TEXT NOT NULL,delivered INTEGER DEFAULT 0,PRIMARY KEY(event_id,target))",
		"INSERT INTO orders VALUES('a',1),('b',1)",
	} {
		if _, err = reader.ExecContext(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	check := func(id string, active, rows int) {
		t.Helper()
		var a, n int
		if err := reader.QueryRowContext(ctx, "SELECT active,(SELECT count(*) FROM outbox) FROM orders WHERE id=?", id).Scan(&a, &n); err != nil {
			t.Fatal(err)
		}
		if a != active || n != rows {
			t.Fatalf("order %s: active=%d rows=%d, want %d/%d", id, a, n, active, rows)
		}
	}
	if err = checkout.Checkout(ctx, db, "a", "event", []string{"sms", "sms"}); err == nil {
		t.Fatal("duplicate recipient accepted")
	}
	check("a", 1, 0)
	if err = checkout.Checkout(ctx, db, "a", "event", []string{"sms", "email"}); err != nil {
		t.Fatal(err)
	}
	check("a", 0, 2)
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, event := range []string{"one", "two"} {
		go func() { <-start; results <- checkout.Checkout(ctx, db, "b", event, []string{"sms"}) }()
	}
	close(start)
	first, second := <-results, <-results
	if (first == nil) == (second == nil) {
		t.Fatalf("expected one commit: %v, %v", first, second)
	}
	if !errors.Is(errors.Join(first, second), orders.ErrConflict) {
		t.Fatalf("unexpected concurrent failure: %v, %v", first, second)
	}
	check("b", 0, 3)
	if _, err = reader.ExecContext(ctx, "INSERT INTO orders VALUES('e',1),('d',1),('c',1)"); err != nil {
		t.Fatal(err)
	}
	var seen []string
	err = checkout.ExportActive(ctx, db.SQLDB(), 2, func(_ context.Context, batch []string) error {
		seen = append(seen, batch...)
		return nil
	})
	if err != nil || !slices.Equal(seen, []string{"c", "d", "e"}) {
		t.Fatal(seen, err)
	}
}

func TestPersistentReceipt(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	db, err := database.Open(connector{&sqlite.Driver{}, filepath.Join(t.TempDir(), "receipt.db") + "?_pragma=busy_timeout(5000)"}, database.Options{MaxOpenConns: 3})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	for _, stmt := range []string{
		"CREATE TABLE checkout_receipts(actor TEXT, request_id TEXT, order_id TEXT, targets TEXT,event_id TEXT UNIQUE,PRIMARY KEY(actor,request_id))",
		"CREATE TABLE orders(id TEXT PRIMARY KEY,active INTEGER NOT NULL)",
		"CREATE TABLE outbox(event_id TEXT,target TEXT,PRIMARY KEY(event_id,target))",
		"INSERT INTO orders VALUES('a',1),('b',1)",
	} {
		if _, err = db.SQLDB().ExecContext(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	if id, err := checkout.CheckoutOnce(ctx, db, "user", "1", "a", "lost", []string{"sms", "sms"}); err == nil || id != "" {
		t.Fatal(id, err)
	}
	type result struct {
		id  string
		err error
	}
	start := make(chan struct{})
	results := make(chan result, 2)
	for _, id := range []string{"event1", "event2"} {
		go func() {
			<-start
			v, e := checkout.CheckoutOnce(ctx, db, "user", "1", "a", id, []string{"sms"})
			results <- result{v, e}
		}()
	}
	close(start)
	a, b := <-results, <-results
	if a.err != nil || b.err != nil || a.id == "" || a.id != b.id {
		t.Fatal(a, b)
	}
	if _, err := checkout.CheckoutOnce(ctx, db, "user", "1", "b", "event3", []string{"sms"}); !errors.Is(err, checkout.ErrSubmissionConflict) {
		t.Fatal(err)
	}
	if id, err := checkout.CheckoutOnce(ctx, db, "other", "1", "b", "event4", []string{"sms"}); err != nil || id != "event4" {
		t.Fatal(id, err)
	}
	var n int
	if err := db.SQLDB().QueryRowContext(ctx, "SELECT count(*) FROM outbox").Scan(&n); err != nil || n != 2 {
		t.Fatal(n, err)
	}
}
