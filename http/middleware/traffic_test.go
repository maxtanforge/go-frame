package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSharedRateLimit(t *testing.T) {
	start := time.Now()
	b := tokenBucket{last: start, burst: 2, tokens: 2, interval: time.Second}
	require.Zero(t, b.take(start))
	require.Zero(t, b.take(start))
	require.Equal(t, time.Millisecond, b.take(start.Add(999*time.Millisecond)))
	require.Zero(t, b.take(start.Add(time.Second)))
	require.Equal(t, time.Second, b.take(start.Add(time.Second)))
	limit, err := RateLimit(time.Minute, 1)
	require.NoError(t, err)
	for i, code := range []int{204, 429} {
		w := httptest.NewRecorder()
		limit(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })).ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
		require.Equal(t, code, w.Code)
		if i == 1 {
			require.NotEmpty(t, w.Header().Get("Retry-After"))
		}
	}
}

func TestConcurrentKeys(t *testing.T) {
	barrier, err := RejectConcurrent(1, func(r *http.Request) (string, error) { return r.URL.Path, nil })
	require.NoError(t, err)
	entered := make(chan struct{})
	done := make(chan struct{})
	release := make(chan struct{})
	block := barrier(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { close(entered); <-release }))
	go func() {
		defer close(done)
		block.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/a", nil))
	}()
	<-entered
	check := func(path string) int {
		w := httptest.NewRecorder()
		barrier(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })).ServeHTTP(w, httptest.NewRequest("POST", path, nil))
		return w.Code
	}
	duplicate, full := check("/a"), check("/b")
	close(release)
	<-done
	require.Equal(t, 409, duplicate)
	require.Equal(t, 503, full)
	require.Equal(t, 204, check("/a"))
	require.Panics(t, func() {
		barrier(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("stop") })).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/a", nil))
	})
	require.Equal(t, 204, check("/a"))
}
