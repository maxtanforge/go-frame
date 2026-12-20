package toolkit

import (
	"net/http"
	"time"

	"github.com/maxtanforge/go-frame/http/middleware"
)

// SubmissionLimits wraps authenticated submissions. The application key
// function should combine actor, operation and a validated submission ID.
func SubmissionLimits(key func(*http.Request) (string, error)) (func(http.Handler) http.Handler, error) {
	rate, err := middleware.RateLimit(100*time.Millisecond, 20)
	if err != nil {
		return nil, err
	}
	guard, err := middleware.RejectConcurrent(100, key)
	if err != nil {
		return nil, err
	}
	return func(next http.Handler) http.Handler { return rate(guard(next)) }, nil
}
