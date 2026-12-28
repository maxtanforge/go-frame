package telemetry

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/maxtanforge/go-frame/internal/errdetail"
	"github.com/maxtanforge/go-frame/internal/isnil"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
)

var dependencyName = regexp.MustCompile(`^(sql|cache|redis|http)\.[a-z][a-z0-9_.-]{0,95}$`)

// Dependency is one immutable operation declared at startup. It borrows the
// adapter's providers and can be reused by concurrent callers.
type Dependency struct {
	tracer          trace.Tracer
	name            string
	spanKind        trace.SpanKind
	duration        metric.Float64Histogram
	kind, operation string
}

// NewDependency binds a fixed name such as sql.orders.read, redis.orders.get,
// cache.orders.read or http.orders.refresh. Never derive names from requests.
// With a meter provider, each completed call also records a duration in seconds.
func (a *Adapter) NewDependency(name string) (*Dependency, error) {
	d, err := a.dependency(name)
	if err != nil {
		return nil, err
	}
	if a.meters != nil {
		d.duration, err = a.meters.Meter(scopeName).Float64Histogram("frame.dependency.duration",
			metric.WithUnit("s"),
			metric.WithDescription("Elapsed time of a logical dependency operation."),
			metric.WithExplicitBucketBoundaries(0.001, 0.0025, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10))
		if err != nil {
			return nil, fmt.Errorf("telemetry: dependency duration: %w", err)
		}
	}
	return &d, nil
}

func (a *Adapter) dependency(name string) (Dependency, error) {
	if a == nil || a.tracer == nil || !dependencyName.MatchString(name) {
		return Dependency{}, errors.New("telemetry: invalid dependency operation")
	}
	kind, operation, _ := strings.Cut(name, ".")
	spanKind := trace.SpanKindClient
	if kind == "http" {
		// Adapter.Transport owns the wire-level client span and W3C propagation.
		spanKind = trace.SpanKindInternal
	}
	return Dependency{tracer: a.tracer, name: name, spanKind: spanKind, kind: kind, operation: operation}, nil
}

// TraceDependency records only a span. Use NewDependency at startup to also
// opt into duration metrics. The callback must pass its context downstream.
func (a *Adapter) TraceDependency(ctx context.Context, name string, fn func(context.Context) error) error {
	d, err := a.dependency(name)
	if err != nil {
		return err
	}
	return d.Run(ctx, fn)
}

// Run executes fn once with a child context. An already expired context skips
// both the call and its telemetry. Callback errors and panics pass through
// unchanged. No statements, keys, arguments or error text are recorded.
func (d *Dependency) Run(ctx context.Context, fn func(context.Context) error) error {
	if d == nil || d.tracer == nil || isnil.Check(ctx) || fn == nil {
		return errors.New("telemetry: invalid dependency call")
	}
	if err := errdetail.ContextError(ctx); err != nil {
		return err
	}
	child, span := d.tracer.Start(ctx, d.name, trace.WithSpanKind(d.spanKind))
	// A directly deferred SDK End can record a propagating panic as an
	// exception event, including its private value. Keep End one frame down.
	defer func() { span.End() }()
	outcome := "error" // Includes panic and runtime.Goexit.
	var start time.Time
	if d.duration != nil {
		start = time.Now()
	}
	defer func() {
		if outcome != "success" {
			span.SetStatus(codes.Error, "")
		}
		if d.duration != nil {
			d.duration.Record(child, time.Since(start).Seconds(), metric.WithAttributes(
				attribute.String("frame.dependency.kind", d.kind),
				attribute.String("frame.dependency.operation", d.operation),
				attribute.String("frame.dependency.outcome", outcome),
			))
		}
	}()
	err := fn(child)
	switch {
	case err == nil:
		outcome = "success"
	case d.duration != nil && errors.Is(err, context.DeadlineExceeded):
		outcome = "timeout"
	case d.duration != nil && errors.Is(err, context.Canceled):
		outcome = "canceled"
	}
	return err
}
