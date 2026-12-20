package respond

import (
	"context"
	"errors"
	"net/http"

	"github.com/maxtanforge/go-frame/auth/principal"
	"github.com/maxtanforge/go-frame/http/httperror"
	"github.com/maxtanforge/go-frame/internal/requestmeta"
	"github.com/maxtanforge/go-frame/telemetry/logger"
	"github.com/maxtanforge/go-frame/validation"
)

// Messages overrides framework defaults. Empty fields preserve the default.
// Explicit application messages and validation diagnostics keep precedence.
type Messages struct {
	Success, Failure, Internal, Invalid, Unauthorized, Timeout string
}

func choose(custom, fallback string) string {
	if custom != "" {
		return custom
	}
	return fallback
}
func messages(ctx context.Context) Messages {
	if f := current(ctx); f != nil {
		return f.policy.Messages
	}
	return Messages{}
}

// ErrorPolicy is copied per router. Callbacks must be concurrency-safe.
type ErrorPolicy struct {
	Messages Messages
	MapError func(error) error
	OnError  func(context.Context, ErrorEvent)
}

// ErrorEvent is a single terminal observation. Err is internal, never a public message.
type ErrorEvent struct {
	Phase, OperationID, TraceID string
	Status, Code                int
	Committed                   bool
	Err                         error
}
type failureKey struct{}
type failure struct {
	policy ErrorPolicy
	event  ErrorEvent
	writer *wroteTracker
	mapped bool
}

func current(ctx context.Context) *failure { f, _ := ctx.Value(failureKey{}).(*failure); return f }

// Wrap observes the final status even for third-party direct writes.
func (p ErrorPolicy) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if current(r.Context()) != nil {
			next.ServeHTTP(w, r)
			return
		}
		f := &failure{policy: p, writer: &wroteTracker{ResponseWriter: w}}
		ctx := context.WithValue(requestmeta.Ensure(r.Context()), failureKey{}, f)
		defer f.finish(ctx)
		next.ServeHTTP(f.writer, r.WithContext(ctx))
	})
}
func (f *failure) finish(ctx context.Context) {
	ev := f.event
	ev.Status, ev.Committed = f.writer.status, f.writer.wrote
	if f.policy.OnError == nil || ev.Err == nil && ev.Status < 400 {
		return
	}
	if ev.Phase == "" {
		ev.Phase = "http"
	}
	ev.OperationID, _, _ = requestmeta.Operation(ctx)
	ev.TraceID = requestmeta.TraceID(ctx)
	if ev.Code == 0 && ev.Status >= 400 {
		ev.Code = ev.Status
	}
	if p, ok := requestmeta.Actor(ctx); ok {
		ctx = principal.IntoContext(ctx, p)
	}
	defer func() {
		if recover() != nil {
			logger.FromContext(ctx).ErrorContext(ctx, "error observer panicked")
		}
	}()
	f.policy.OnError(ctx, ev)
}
func note(ctx context.Context, phase string, err error) {
	if f := current(ctx); f != nil {
		if f.event.Phase == "" {
			f.event.Phase = phase
		}
		if f.event.Err == nil {
			f.event.Err = err
		} else if err != nil {
			f.event.Err = errors.Join(f.event.Err, err)
		}
	}
}

// Failure marks a framework-owned error so business mappers cannot reclassify it.
func Failure(ctx context.Context, phase string, err error) error {
	if err != nil {
		if f := current(ctx); f != nil {
			f.mapped = true
			f.event.Phase = phase
		}
	}
	return err
}

func applyPolicy(ctx context.Context, err error) error {
	f := current(ctx)
	if f == nil || f.mapped || err == nil || f.policy.MapError == nil {
		return err
	}
	f.mapped = true
	var app *httperror.Error
	var issues *validation.Errors
	var field *validation.FieldError
	if errors.As(err, &app) || errors.As(err, &issues) || errors.As(err, &field) || errors.Is(err, validation.ErrSchema) || errors.Is(err, validation.ErrLimit) || errors.Is(err, principal.ErrUnauthenticated) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	mapped := f.policy.MapError(err)
	if mapped == nil {
		return err
	}
	if errors.Is(mapped, err) {
		return mapped
	}
	return errors.Join(mapped, err)
}
