package sqlitetest_test

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/maxtanforge/go-frame/database"
	"github.com/maxtanforge/go-frame/examples/database/transactions/internal/delivery"
	"modernc.org/sqlite"
)

func TestPendingDeliveryRecovery(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	// One connection also catches sending while the SELECT still holds the pool.
	db, err := database.Open(connector{&sqlite.Driver{}, filepath.Join(t.TempDir(), "pending.db")}, database.Options{MaxOpenConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	pool := db.SQLDB()
	for _, stmt := range []string{
		"CREATE TABLE outbox(event_id TEXT NOT NULL,target TEXT NOT NULL,delivered INTEGER NOT NULL DEFAULT 0,PRIMARY KEY(event_id,target))",
		"INSERT INTO outbox VALUES ('b','sms',0),('a','sms',0),('a','email',0),('a','done',1)",
	} {
		if _, err := pool.ExecContext(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	failed := errors.New("receiver unavailable")
	var calls []delivery.Key
	send := func(_ context.Context, k delivery.Key) error {
		calls = append(calls, k)
		if len(calls) == 1 {
			return failed
		}
		return nil
	}
	for _, limit := range []int{0, 201} {
		if _, err := delivery.DeliverPending(ctx, pool, limit, send); err == nil || len(calls) != 0 {
			t.Fatal("accepted invalid limit")
		}
	}
	if n, err := delivery.DeliverPending(ctx, pool, 2, send); !errors.Is(err, failed) || n != 1 {
		t.Fatal(n, err)
	}
	child, stop := context.WithCancel(ctx)
	stop()
	if n, err := delivery.DeliverPending(child, pool, 2, send); !errors.Is(err, context.Canceled) || n != 0 {
		t.Fatal(n, err)
	}
	if n, err := delivery.DeliverPending(ctx, pool, 2, send); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	if n, err := delivery.DeliverPending(ctx, pool, 2, send); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	want := []delivery.Key{{EventID: "a", Target: "email"}, {EventID: "a", Target: "sms"}, {EventID: "a", Target: "email"}, {EventID: "b", Target: "sms"}}
	if !slices.Equal(calls, want) {
		t.Fatal(calls)
	}
}
