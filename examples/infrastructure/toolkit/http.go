package toolkit

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/maxtanforge/go-frame/concurrency"
	"github.com/maxtanforge/go-frame/http/middleware"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/telemetry/trace"
)

// NewAdmission bounds concurrent handler executions and their waiting callers.
// Admitted handlers hold a slot until they return, waiters give up after wait,
// and exhaustion answers 503. Mount probes outside this middleware.
func NewAdmission(limiter *concurrency.Limiter, wait time.Duration) (func(http.Handler) http.Handler, error) {
	return middleware.Admission(limiter, middleware.AdmissionOptions{WaitTimeout: wait})
}

// NewHTTP assembles transport middleware directly on chi instead of
// router.New: trace correlation first, then access logging with an event
// hook, then a cooperative deadline for each API group. The report group also
// runs under bounded admission. Response entry points come from the respond
// capability package.
func NewHTTP(lg *slog.Logger, onRequest func(context.Context, middleware.RequestEvent)) (http.Handler, error) {
	limiter, err := NewLimiter(8)
	if err != nil {
		return nil, err
	}
	admission, err := NewAdmission(limiter, 50*time.Millisecond)
	if err != nil {
		return nil, err
	}
	r := chi.NewRouter()
	r.Use(trace.Middleware(trace.WithGenerateError(func(err error) {
		lg.Error("trace id generation failed", "error", err)
	})))
	r.Use(middleware.AccessLog(lg, middleware.AccessOptions{OnRequest: onRequest}))
	r.Group(func(g chi.Router) {
		g.Use(middleware.Deadline(10 * time.Second))
		g.Get("/status", respond.Adapter(func(_ http.ResponseWriter, r *http.Request) (any, error) {
			data := map[string]string{"trace": trace.FromContext(r.Context())}
			return respond.WithMessage(data, "toolkit is running"), nil
		}))
	})
	// A ninth concurrent report waits up to 50ms for a slot, then receives 503.
	r.Group(func(g chi.Router) {
		g.Use(middleware.Deadline(10*time.Second), admission)
		g.Get("/report", respond.Adapter(func(_ http.ResponseWriter, _ *http.Request) (any, error) {
			return map[string]int{"occupancy": Occupancy(limiter)}, nil
		}))
	})
	return r, nil
}
