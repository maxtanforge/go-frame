package transactionexample

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/maxtanforge/go-frame/database"
)

// ErrSubmissionConflict indicates that the caller reused a key for other data.
var ErrSubmissionConflict = errors.New("checkout request key already used with different input")

// CheckoutOnce is a SQLite example. Authorize every attempt first. Use an
// authenticated actor and a server-generated event ID for a new submission.
// The receipt, transition and outbox rows commit together.
func CheckoutOnce(ctx context.Context, db *database.DB, actor, key, orderID, eventID string, targets []string) (string, error) {
	if actor == "" || key == "" || len(key) > 128 || orderID == "" || eventID == "" || len(targets) == 0 {
		return "", errors.New("incomplete submission")
	}
	payload, err := json.Marshal(targets)
	if err != nil {
		return "", err
	}
	return database.WithTxResult(ctx, db, nil, func(tx *sql.Tx) (string, error) {
		claim, err := tx.ExecContext(ctx,
			"INSERT INTO checkout_receipts(actor,request_id,order_id,targets,event_id) VALUES(?,?,?,?,?) ON CONFLICT(actor,request_id) DO NOTHING", actor, key, orderID, string(payload), eventID)
		if err != nil {
			return "", err
		}
		count, err := claim.RowsAffected()
		if err != nil {
			return "", err
		}
		if count == 1 {
			return eventID, CheckoutInTx(ctx, tx, orderID, eventID, targets)
		}
		var priorOrder, priorTargets, committed string
		if err := tx.QueryRowContext(ctx,
			"SELECT order_id,targets,event_id FROM checkout_receipts WHERE actor=? AND request_id=?", actor, key).Scan(&priorOrder, &priorTargets, &committed); err != nil {
			return "", err
		}
		if priorOrder != orderID || priorTargets != string(payload) {
			return "", ErrSubmissionConflict
		}
		return committed, nil
	})
}
