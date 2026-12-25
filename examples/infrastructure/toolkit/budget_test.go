package toolkit

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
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
	budget, err := NewBudget(2)
	require.NoError(t, err)
	var active, peak atomic.Int32
	work := func(context.Context) error {
		current := active.Add(1)
		for {
			highest := peak.Load()
			if current <= highest || peak.CompareAndSwap(highest, current) {
				break
			}
		}
		time.Sleep(5 * time.Millisecond)
		active.Add(-1)
		return nil
	}
	var workers sync.WaitGroup
	for range 8 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for {
				// Eight callers compete for two slots and two waiting places; the
				// budget never queues beyond that, so the rest try again shortly.
				err := RunBudgeted(context.Background(), budget, work)
				if errors.Is(err, concurrency.ErrOverloaded) {
					time.Sleep(time.Millisecond)
					continue
				}
				require.NoError(t, err)
				return
			}
		}()
	}
	workers.Wait()
	require.LessOrEqual(t, peak.Load(), int32(2), "并发不得超过预算")
	load := BudgetLoad(budget)
	require.Equal(t, 2, load.Capacity)
	require.Equal(t, 2, load.MaxWaiters)
	require.Equal(t, 0, load.InUse, "全部工作结束后预算必须空闲")

	require.NoError(t, StopBudget(context.Background(), budget))
	require.ErrorIs(t, RunBudgeted(context.Background(), budget, work), concurrency.ErrClosed)
	require.NoError(t, AbortBudget(budget))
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
