package redis_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/maxtanforge/go-frame/redis"
	goredis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

// The application owns topology and discovery. The counter borrows the primary.
func TestSentinelCounter(t *testing.T) {
	addr := os.Getenv("FRAME_TEST_SENTINEL_ADDR")
	if addr == "" {
		t.Skip("set FRAME_TEST_SENTINEL_ADDR and FRAME_TEST_SENTINEL_MASTER")
	}
	master := os.Getenv("FRAME_TEST_SENTINEL_MASTER")
	require.NotEmpty(t, master)
	client := goredis.NewFailoverClient(&goredis.FailoverOptions{SentinelAddrs: []string{addr}, MasterName: master, ContextTimeoutEnabled: true, MaxRetries: -1})
	defer func() { require.NoError(t, client.Close()) }()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	require.NoError(t, client.Ping(ctx).Err())
	counter, err := redis.NewWindowCounter(client, redis.CounterOptions{Namespace: "test-counter"})
	require.NoError(t, err)
	_, err = counter.Increment(ctx, "sentinel", time.Second)
	require.NoError(t, err)
}
