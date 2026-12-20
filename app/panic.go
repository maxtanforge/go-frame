package app

import "github.com/maxtanforge/go-frame/internal/errdetail"

// PanicError retains a panic recovered at an App/Group Run/Shutdown/Close,
// Task, Hook, Cleanup, or OnShutdown boundary. Use
// errors.As to obtain the diagnostic through service names and joined errors.
// Stack and Value may contain application data; choose an appropriate log sink.
type PanicError errdetail.PanicError

func (e *PanicError) Error() string { return (*errdetail.PanicError)(e).Error() }

// Value returns the recovered value.
func (e *PanicError) Value() any { return (*errdetail.PanicError)(e).Value() }

// Stack returns a copy of the diagnostic stack.
func (e *PanicError) Stack() []byte { return (*errdetail.PanicError)(e).Stack() }

// Unwrap retains a panic value implementing error.
func (e *PanicError) Unwrap() error { return (*errdetail.PanicError)(e).Unwrap() }

func runSafely(run func() error) (err error) {
	defer func() {
		if value := recover(); value != nil {
			err = (*PanicError)(errdetail.Capture(value))
		}
	}()
	return run()
}
