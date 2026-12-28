package telemetry_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/maxtanforge/go-frame/telemetry/otel"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

func TestDependencyDuration(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	rec := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec))
	defer func() { require.NoError(t, mp.Shutdown(t.Context())) }()
	defer func() { require.NoError(t, tp.Shutdown(t.Context())) }()
	adapter, err := telemetry.New(telemetry.Options{TracerProvider: tp, MeterProvider: mp})
	require.NoError(t, err)
	for _, name := range []string{"orders", "http.orders/42", "redis.key:42", "sql.SELECT *", "http.orders?token=secret"} {
		_, err := adapter.NewDependency(name)
		require.Error(t, err)
		require.NotContains(t, err.Error(), name)
	}

	want := make(map[string]uint64)
	for _, tc := range []struct {
		kind, outcome string
		cause         error
	}{
		{"sql", "success", nil},
		{"redis", "error", errors.New("private redis key")},
		{"http", "timeout", fmt.Errorf("private url: %w", context.DeadlineExceeded)},
		{"cache", "canceled", context.Canceled},
	} {
		op, err := adapter.NewDependency(tc.kind + ".orders.read")
		require.NoError(t, err)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		require.ErrorIs(t, op.Run(ctx, func(context.Context) error {
			t.Fatal("canceled call reached the dependency")
			return nil
		}), context.Canceled)
		require.Error(t, op.Run(t.Context(), nil))
		for range 2 {
			err = op.Run(t.Context(), func(child context.Context) error {
				require.True(t, trace.SpanContextFromContext(child).IsValid())
				return tc.cause
			})
			if tc.cause == nil {
				require.NoError(t, err)
			} else {
				require.Same(t, tc.cause, err)
			}
		}
		want[tc.kind+"."+tc.outcome] = 2
	}
	op, err := adapter.NewDependency("sql.orders.read")
	require.NoError(t, err)
	require.PanicsWithValue(t, "private", func() {
		_ = op.Run(t.Context(), func(context.Context) error { panic("private") })
	})
	want["sql.error"] = 1
	spans := rec.Ended()
	require.Len(t, spans, 9)
	for _, span := range spans {
		require.Empty(t, span.Status().Description)
		require.Empty(t, span.Events())
		if span.Name() == "http.orders.read" {
			require.Equal(t, trace.SpanKindInternal, span.SpanKind())
		} else {
			require.Equal(t, trace.SpanKindClient, span.SpanKind())
		}
	}

	var result metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(t.Context(), &result))
	require.Len(t, result.ScopeMetrics, 1)
	families := result.ScopeMetrics[0].Metrics
	require.Len(t, families, 1)
	require.Equal(t, "frame.dependency.duration", families[0].Name)
	require.Equal(t, "s", families[0].Unit)
	hist, ok := families[0].Data.(metricdata.Histogram[float64])
	require.True(t, ok)
	got := make(map[string]uint64)
	for _, p := range hist.DataPoints {
		require.NotEmpty(t, p.Bounds)
		require.GreaterOrEqual(t, p.Sum, 0.0)
		require.Equal(t, 3, p.Attributes.Len())
		value := func(key attribute.Key) string {
			v, found := p.Attributes.Value(key)
			require.True(t, found)
			return v.AsString()
		}
		require.Equal(t, "orders.read", value("frame.dependency.operation"))
		got[value("frame.dependency.kind")+"."+value("frame.dependency.outcome")] = p.Count
	}
	require.Equal(t, want, got)
}
