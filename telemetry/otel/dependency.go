package telemetry

import (
	"context"
	"errors"
	"regexp"

	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

var dependencyName = regexp.MustCompile(`^(sql|cache)\.[a-z][a-z0-9_.-]{0,95}$`)

// TraceDependency records one client span under the caller's active request.
// Use a constant such as sql.orders.list or cache.catalog.read, never user data.
// The callback must pass the supplied child context to the underlying operation.
// The adapter never records statements, keys, arguments or error text.
func (a *Adapter) TraceDependency(ctx context.Context, name string, fn func(context.Context) error) error {
	if a == nil || a.tracer == nil || ctx == nil || fn == nil || !dependencyName.MatchString(name) {
		return errors.New("telemetry: invalid dependency operation")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	child, span := a.tracer.Start(ctx, name, trace.WithSpanKind(trace.SpanKindClient))
	success := false
	defer func() {
		if !success {
			span.SetStatus(codes.Error, "")
		}
		span.End()
	}()
	err := fn(child)
	success = err == nil
	return err
}
