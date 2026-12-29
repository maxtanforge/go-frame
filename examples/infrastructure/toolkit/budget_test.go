package toolkit

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/maxtanforge/go-frame/concurrency"
	httpclient "github.com/maxtanforge/go-frame/http/client"
	"github.com/maxtanforge/go-frame/redis"
	"github.com/stretchr/testify/require"
)

func TestMapOrderedKeepsInputOrderAndStopsOnError(t *testing.T) {
	square := func(_ context.Context, n int) (int, error) { return n * n, nil }
	results, err := MapOrdered(context.Background(), 4, []int{5, 1, 4, 2, 3}, square)
	require.NoError(t, err)
	require.Equal(t, []int{25, 1, 16, 4, 9}, results, "结果顺序必须与输入一致")

	var calls atomic.Int32
	_, err = MapOrdered(context.Background(), 1, []int{1, 2, 3}, func(_ context.Context, n int) (int, error) {
		calls.Add(1)
		if n == 2 {
			return 0, errors.New("boom")
		}
		return n, nil
	})
	require.EqualError(t, err, "boom")
	require.Equal(t, int32(2), calls.Load(), "首个错误之后不再处理剩余输入")
}

func TestBudgetBoundsConcurrencyAndStops(t *testing.T) {
	for _, workers := range []int{0, -1} {
		budget, err := NewBudget(workers)
		require.Error(t, err)
		require.Nil(t, budget)
	}
	synctest.Test(t, func(t *testing.T) {
		budget, err := NewBudget(2)
		require.NoError(t, err)
		ctx := t.Context()
		release := make(chan struct{})
		var calls atomic.Int32
		work := func(ctx context.Context) error {
			calls.Add(1)
			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}

		// Freeze both workers until all eight callers have reached admission.
		// Wait observes the blocked callers without consuming the 50ms budget.
		results := make(chan error, 8)
		for range cap(results) {
			go func() { results <- RunBudgeted(ctx, budget, work) }()
		}
		synctest.Wait()
		load, started, rejected := BudgetLoad(budget), calls.Load(), len(results)
		close(release)
		synctest.Wait()
		require.Equal(t, concurrency.LimiterStats{
			Capacity: 2, MaxWaiters: 2, InUse: 2, Waiting: 2, Rejected: 4,
		}, load)
		require.Equal(t, int32(2), started)
		require.Equal(t, 4, rejected)
		require.Len(t, results, 8)
		for range rejected {
			require.ErrorIs(t, <-results, concurrency.ErrOverloaded)
		}
		for range cap(results) - rejected {
			require.NoError(t, <-results)
		}
		// Retry rejected calls only after the slots have been released.
		for range rejected {
			require.NoError(t, RunBudgeted(ctx, budget, work))
		}
		require.Equal(t, int32(8), calls.Load())
		require.Zero(t, BudgetLoad(budget).InUse)
		require.Zero(t, BudgetLoad(budget).Waiting)
		require.NoError(t, StopBudget(ctx, budget))
		require.ErrorIs(t, RunBudgeted(ctx, budget, work), concurrency.ErrClosed)
		require.NoError(t, AbortBudget(budget))
	})
}

func TestTryEnterRejectsWhenSaturated(t *testing.T) {
	limiter, err := NewLimiter(1)
	require.NoError(t, err)
	release, ok := TryEnter(limiter)
	require.True(t, ok)
	require.Equal(t, 1, Occupancy(limiter))

	second, ok := TryEnter(limiter)
	require.False(t, ok, "占满时不得排队等待")
	require.Nil(t, second)

	release()
	third, ok := TryEnter(limiter)
	require.True(t, ok)
	third()
	require.Equal(t, 0, Occupancy(limiter))
}

func TestCachedJSONHelpersRoundTrip(t *testing.T) {
	store, err := NewMemoryCache(8)
	require.NoError(t, err)
	type profile struct {
		Name string `json:"name"`
	}
	ctx := context.Background()
	require.NoError(t, SetCachedJSON(ctx, store, "profile:1", profile{Name: "Ada"}, time.Minute))
	got, ok, err := GetCachedJSON[profile](ctx, store, "profile:1")
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, profile{Name: "Ada"}, got)

	_, ok, err = GetCachedJSON[profile](ctx, store, "missing")
	require.NoError(t, err)
	require.False(t, ok)

	// A present value that cannot be decoded is still a hit, not a miss.
	require.NoError(t, store.Set(ctx, "corrupt", []byte("{"), time.Minute))
	_, ok, err = GetCachedJSON[profile](ctx, store, "corrupt")
	require.Error(t, err)
	require.True(t, ok)
}

func TestRateLimiterBorrowsPoolClient(t *testing.T) {
	pool, err := redis.Open(redis.Options{Addr: "localhost:6379"})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, pool.Close()) })
	_, err = NewRateLimiter(pool, "toolkit")
	require.NoError(t, err, "构造只借用客户端，不连接 Redis")
}

func TestFetchReturnsRawBodyAndMapsStatus(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/missing") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte("plain text"))
	}))
	t.Cleanup(upstream.Close)
	client, err := NewFetcher(nil)
	require.NoError(t, err)
	t.Cleanup(func() { CloseFetcher(client) })

	body, err := Fetch(context.Background(), client, upstream.URL+"/text")
	require.NoError(t, err)
	require.Equal(t, "plain text", string(body))

	_, err = Fetch(context.Background(), client, upstream.URL+"/missing")
	var status *httpclient.StatusError
	require.ErrorAs(t, err, &status)
	require.Equal(t, http.StatusNotFound, status.StatusCode)
}
