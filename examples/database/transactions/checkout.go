package transactionexample

import (
	"context"
	"database/sql"
	"errors"

	"github.com/maxtanforge/go-frame/database"
	"github.com/maxtanforge/go-frame/examples/database/transactions/internal/delivery"
	"github.com/maxtanforge/go-frame/examples/database/transactions/internal/orders"
)

// Checkout applies one transition and records its recipients atomically.
// A separate worker scans pending rows. Retrying a send never repeats checkout.
func Checkout(ctx context.Context, db *database.DB, orderID, eventID string, targets []string) error {
	if orderID == "" || eventID == "" || len(targets) == 0 {
		return errors.New("incomplete checkout")
	}
	return db.WithTx(ctx, nil, func(tx *sql.Tx) error {
		return CheckoutInTx(ctx, tx, orderID, eventID, targets)
	})
}

// CheckoutInTx joins the caller's transaction without opening a second pool
// connection. The owner must propagate any error and decide commit or rollback.
func CheckoutInTx(ctx context.Context, tx *sql.Tx, orderID, eventID string, targets []string) error {
	if tx == nil || orderID == "" || eventID == "" || len(targets) == 0 {
		return errors.New("incomplete checkout")
	}
	if err := orders.End(ctx, tx, orderID); err != nil {
		return err
	}
	for _, target := range targets {
		if target == "" {
			return errors.New("empty target")
		}
		if err := delivery.Enqueue(ctx, tx, delivery.Key{EventID: eventID, Target: target}); err != nil {
			return err
		}
	}
	return nil
}

// CheckoutAndSignal wakes a worker only after commit. A nonempty returned ID
// confirms the write even if the wake-up failed. The outbox remains authoritative.
func CheckoutAndSignal(ctx context.Context, db *database.DB, orderID, eventID string, targets []string, wake func(context.Context, string) error) (string, error) {
	if wake == nil {
		return "", errors.New("worker signal required")
	}
	committed, err := database.WithTxResult(ctx, db, nil, func(tx *sql.Tx) (string, error) {
		return eventID, CheckoutInTx(ctx, tx, orderID, eventID, targets)
	})
	if err != nil {
		return "", err
	}
	return committed, wake(ctx, committed)
}
