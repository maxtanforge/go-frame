package redis

import (
	"context"
	"math"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type elapsedContext struct{ context.Context }

func (elapsedContext) Deadline() (time.Time, bool) { return time.Unix(1, 0), true }

func TestOpenReadyChecksDeadlineBeforeConstruction(t *testing.T) {
	pool, err := OpenReady(elapsedContext{t.Context()}, Options{})
	require.Nil(t, pool)
	require.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestRejectDatabaseIndexOverflow(t *testing.T) {
	if strconv.IntSize < 64 {
		t.Skip("int already limits database indexes to 32 bits")
	}
	index := int64(math.MaxInt32) + 1
	pool, err := Open(Options{Addr: "cache:6379", DB: int(index)})
	if pool != nil {
		require.NoError(t, pool.Close())
	}
	require.Error(t, err)
	require.Nil(t, pool)
}
