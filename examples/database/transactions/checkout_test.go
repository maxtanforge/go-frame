package transactionexample

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/maxtanforge/go-frame/examples/database/transactions/internal/delivery"
	"github.com/maxtanforge/go-frame/examples/database/transactions/internal/orders"
	"github.com/stretchr/testify/require"
)

func TestCheckout(t *testing.T) {
	svc, mock := serviceFixture(t)
	db := svc.Transactions.(SQLTransactions).DB
	ctx := t.Context()
	approve := func() error { return Checkout(ctx, db, "order", "event", []string{"a", "b"}) }
	failure := errors.New("write failed")
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE orders").WithArgs("order").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectRollback()
	require.ErrorIs(t, approve(), orders.ErrConflict)
	for _, fail := range []bool{true, false} {
		mock.ExpectBegin()
		mock.ExpectExec("UPDATE orders").WithArgs("order").WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec("INSERT INTO outbox").WithArgs("event", "a").WillReturnResult(sqlmock.NewResult(1, 1))
		last := mock.ExpectExec("INSERT INTO outbox").WithArgs("event", "b")
		if fail {
			last.WillReturnError(failure)
			mock.ExpectRollback()
			require.ErrorIs(t, approve(), failure)
		} else {
			last.WillReturnResult(sqlmock.NewResult(2, 1))
			mock.ExpectCommit()
			require.NoError(t, approve())
		}
	}
	// Only pending recipients are sent. An unsuccessful attempt leaves no acknowledgement.
	var sends []string
	attempt := func(target string, done bool, sendErr error) error {
		mock.ExpectQuery("SELECT delivered").WithArgs("event", target).WillReturnRows(sqlmock.NewRows([]string{"delivered"}).AddRow(done))
		if !done && sendErr == nil {
			mock.ExpectExec("UPDATE outbox").WithArgs("event", target).WillReturnResult(sqlmock.NewResult(0, 1))
		}
		return delivery.Deliver(ctx, db.SQLDB(), delivery.Key{EventID: "event", Target: target}, func(_ context.Context, k delivery.Key) error { sends = append(sends, k.Target); return sendErr })
	}
	require.NoError(t, attempt("a", false, nil))
	require.ErrorIs(t, attempt("b", false, failure), failure)
	require.NoError(t, attempt("a", true, nil))
	require.NoError(t, attempt("b", false, nil))
	require.Equal(t, []string{"a", "b", "b"}, sends)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestSignalAfterCommit(t *testing.T) {
	svc, mock := serviceFixture(t)
	db := svc.Transactions.(SQLTransactions).DB
	failCommit := errors.New("unknown commit outcome")
	failSignal := errors.New("worker unavailable")
	calls := 0
	for _, commitErr := range []error{failCommit, nil} {
		mock.ExpectBegin()
		mock.ExpectExec("UPDATE orders").WithArgs("order").WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec("INSERT INTO outbox").WithArgs("event", "a").WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectCommit().WillReturnError(commitErr)
		id, err := CheckoutAndSignal(t.Context(), db, "order", "event", []string{"a"}, func(_ context.Context, key string) error {
			calls++
			require.NoError(t, mock.ExpectationsWereMet())
			require.Equal(t, "event", key)
			return failSignal
		})
		if commitErr != nil {
			require.Empty(t, id)
			require.ErrorIs(t, err, failCommit)
			require.Zero(t, calls)
		} else {
			require.Equal(t, "event", id)
			require.ErrorIs(t, err, failSignal)
			require.Equal(t, 1, calls)
		}
	}
}
