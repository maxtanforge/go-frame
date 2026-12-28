package errdetail

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"time"

	"github.com/maxtanforge/go-frame/internal/isnil"
)

// PanicError retains the recovered value and stack for trusted diagnostics.
type PanicError struct {
	value any
	stack []byte
}

func Capture(value any) *PanicError { return &PanicError{value: value, stack: debug.Stack()} }
func (e *PanicError) Error() string { return fmt.Sprintf("panic: %v", e.value) }
func (e *PanicError) Stack() []byte { return append([]byte(nil), e.stack...) }
func (e *PanicError) Value() any    { return e.value }
func (e *PanicError) Unwrap() error { cause, _ := e.value.(error); return cause }

// PreserveCause keeps a mapped error first without discarding the original
// failure. A mapper returning a nil pointer through error declined to map it.
func PreserveCause(mapped, original error) error {
	if isnil.Check(mapped) {
		return original
	}
	if original == nil || errors.Is(mapped, original) {
		return mapped
	}
	return errors.Join(mapped, original)
}

// Only accepts a single wrapping chain. Joins and recovered panics are diagnostic failures.
func Only(err, sentinel error) bool {
	for ; err != nil; err = errors.Unwrap(err) {
		if _, ok := err.(interface {
			Stack() []byte
			Value() any
		}); ok { //nolint:errorlint // Each wrapping layer must be checked before descending.
			return false
		}
		if err == sentinel { //nolint:errorlint // Exact sentinel identity is intentional.
			return true
		}
	}
	return false
}

// ContextError includes a deadline whose timer callback has not run yet.
func ContextError(ctx context.Context) error {
	return ContextErrorAt(ctx, time.Time{})
}

// ContextErrorAt compares the deadline with the observed completion time.
// A zero value checks the current time only when a deadline is set.
func ContextErrorAt(ctx context.Context, at time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if d, ok := ctx.Deadline(); ok {
		if at.IsZero() {
			at = time.Now()
		}
		if !at.Before(d) {
			return context.DeadlineExceeded
		}
	}
	return nil
}
