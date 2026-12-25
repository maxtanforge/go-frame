package toolkit

import (
	"context"
	"errors"
	"time"

	"github.com/maxtanforge/go-frame/concurrency"
)

// NewBudget bounds work that shares one execution budget, for example jobs
// dispatched from HTTP and from background workers. Running callbacks never
// exceed workers; at most workers callers may wait briefly for a slot, and any
// further caller receives ErrOverloaded at once instead of queueing. The owner
// stops the budget on shutdown. workers must be positive.
func NewBudget(workers int) (*concurrency.Executor, error) {
	if workers <= 0 {
		return nil, errors.New("toolkit: workers must be positive")
	}
	return concurrency.NewExecutor(concurrency.ExecutorOptions{
		Concurrency: workers,
		MaxWaiters:  workers,
		WaitTimeout: 50 * time.Millisecond,
	})
}

// RunBudgeted executes one callback under the shared budget. The callback
// receives the budget's run context and must honor it.
func RunBudgeted(ctx context.Context, budget *concurrency.Executor, work func(context.Context) error) error {
	return budget.Execute(ctx, work)
}

// StopBudget rejects new work, cancels admission waiters and waits within ctx
// for active callbacks to finish.
func StopBudget(ctx context.Context, budget *concurrency.Executor) error {
	return budget.Shutdown(ctx)
}

// AbortBudget stops admission and cancels active callbacks without waiting;
// reserve it for a shutdown whose budget has already run out.
func AbortBudget(budget *concurrency.Executor) error {
	return budget.Close()
}

// BudgetLoad reports the capacity, occupancy and cumulative rejections of a
// budget. It is an observation for logs and metrics, not a reservation.
func BudgetLoad(budget *concurrency.Executor) concurrency.LimiterStats {
	return budget.Stats()
}

// MapOrdered transforms items with a fixed number of workers and keeps the
// input order. The first error cancels the remaining work.
func MapOrdered[T, R any](ctx context.Context, workers int, items []T, transform func(context.Context, T) (R, error)) ([]R, error) {
	return concurrency.Map(ctx, items, workers, transform)
}

// TryEnter takes a slot without waiting and never queues. ok is false when the
// limiter is saturated; a successful entry must be released exactly once.
func TryEnter(limiter *concurrency.Limiter) (release func(), ok bool) {
	return limiter.TryAcquire()
}

// Occupancy reports how many admissions a limiter holds at observation time.
func Occupancy(limiter *concurrency.Limiter) int {
	return limiter.InUse()
}
