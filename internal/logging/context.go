// Package logging shares request-scoped slog values and error attributes.
// It owns no handlers, outputs or configuration.
package logging

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/maxtanforge/go-frame/internal/errdetail"
)

type contextKey struct{}

// IntoContext binds a borrowed logger without changing its handler.
func IntoContext(ctx context.Context, l *slog.Logger) context.Context {
	return context.WithValue(ctx, contextKey{}, l)
}

// FromContext prefers the request logger to slog.Default.
func FromContext(ctx context.Context) *slog.Logger {
	return FromContextOr(ctx, nil)
}

// FromContextOr uses the adapter's fallback only when no logger is bound.
func FromContextOr(ctx context.Context, fallback *slog.Logger) *slog.Logger {
	if ctx != nil {
		if l, ok := ctx.Value(contextKey{}).(*slog.Logger); ok && l != nil {
			return l
		}
	}
	if fallback != nil {
		return fallback
	}
	return slog.Default()
}

// ErrAttrs preserves the concrete error type and bounds diagnostic text.
func ErrAttrs(err error) []slog.Attr {
	if err == nil {
		return nil
	}
	return []slog.Attr{
		slog.String("error_name", fmt.Sprintf("%T", err)),
		slog.String("error_message", errdetail.Message(err)),
	}
}
