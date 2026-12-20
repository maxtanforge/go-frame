package database

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSQLResultCommitBoundary(t *testing.T) {
	failure := errors.New("failed")
	for _, tc := range []struct {
		name                    string
		begin, callback, commit error
		want                    string
		commits, rollbacks      int
	}{
		{"success", nil, nil, nil, "confirmed", 1, 0},
		{"begin", failure, nil, nil, "", 0, 0},
		{"callback", nil, failure, nil, "", 0, 1},
		{"commit", nil, nil, failure, "", 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := &txState{beginErr: tc.begin, commitErr: tc.commit}
			db, err := Open(txConnector{state}, Options{})
			require.NoError(t, err)
			defer func() { _ = db.Close() }()
			value, err := WithTxResult(t.Context(), db, &sql.TxOptions{ReadOnly: true}, func(tx *sql.Tx) (string, error) {
				require.NotNil(t, tx)
				return "confirmed", tc.callback
			})
			if tc.want == "" {
				require.ErrorIs(t, err, failure)
			} else {
				require.NoError(t, err)
			}
			require.Equal(t, tc.want, value)
			require.Equal(t, tc.commits, state.commits)
			require.Equal(t, tc.rollbacks, state.rollbacks)
		})
	}
	_, err := WithTxResult[string](context.Background(), nil, nil, nil)
	require.Error(t, err)
}
