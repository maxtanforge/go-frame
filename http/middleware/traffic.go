package middleware

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/maxtanforge/go-frame/http/httperror"
	"github.com/maxtanforge/go-frame/http/respond"
)

// RateLimit creates a process-local token bucket shared by all routes using
// this wrapper. One token is replenished per interval, up to burst.
func RateLimit(interval time.Duration, burst int) (func(http.Handler) http.Handler, error) {
	if interval <= 0 || burst < 1 {
		return nil, errors.New("middleware: positive rate interval and burst required")
	}
	bucket := tokenBucket{last: time.Now(), tokens: burst, burst: burst, interval: interval}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if err := r.Context().Err(); err != nil {
				respond.WriteError(w, r, err)
				return
			}
			if wait := bucket.take(time.Now()); wait > 0 {
				seconds := 1 + (wait-1)/time.Second
				w.Header().Set("Retry-After", strconv.FormatInt(int64(seconds), 10))
				respond.WriteError(w, r, &httperror.Error{Status: http.StatusTooManyRequests, Message: http.StatusText(http.StatusTooManyRequests)})
				return
			}
			next.ServeHTTP(w, r)
		})
	}, nil
}

type tokenBucket struct {
	mu            sync.Mutex
	last          time.Time
	tokens, burst int
	interval      time.Duration
}

func (b *tokenBucket) take(now time.Time) time.Duration {
	b.mu.Lock()
	defer b.mu.Unlock()
	elapsed := now.Sub(b.last)
	if elapsed >= b.interval {
		count := elapsed / b.interval
		b.tokens += int(min(count, time.Duration(b.burst-b.tokens)))
		b.last = b.last.Add(count * b.interval)
	}
	if b.tokens == 0 {
		return b.interval - max(0, now.Sub(b.last))
	}
	b.tokens--
	return 0
}

// RejectConcurrent rejects simultaneous submissions with the same trusted,
// application-scoped key. Share a wrapper across the intended routes. It does
// not persist results or provide idempotency across replicas or after return.
func RejectConcurrent(capacity int, key func(*http.Request) (string, error)) (func(http.Handler) http.Handler, error) {
	if capacity < 1 || key == nil {
		return nil, errors.New("middleware: positive capacity and key function required")
	}
	var mu sync.Mutex
	active := map[string]struct{}{}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if err := r.Context().Err(); err != nil {
				respond.WriteError(w, r, err)
				return
			}
			k, err := key(r)
			if err != nil {
				respond.WriteError(w, r, err)
				return
			}
			if len(k) > 512 || strings.TrimSpace(k) == "" {
				respond.WriteError(w, r, &httperror.Error{Status: http.StatusBadRequest, Message: "invalid submission key"})
				return
			}
			mu.Lock()
			_, duplicate := active[k]
			full := len(active) >= capacity
			if !duplicate && !full {
				active[k] = struct{}{}
			}
			mu.Unlock()
			if duplicate || full {
				status := http.StatusConflict
				if !duplicate {
					status = http.StatusServiceUnavailable
				}
				respond.WriteError(w, r, &httperror.Error{Status: status, Message: http.StatusText(status)})
				return
			}
			defer func() { mu.Lock(); delete(active, k); mu.Unlock() }()
			next.ServeHTTP(w, r)
		})
	}, nil
}
