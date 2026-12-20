package telemetry_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/maxtanforge/go-frame/telemetry/otel"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

func TestRequestDependencySpans(t *testing.T) {
	rec := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec))
	defer func() { _ = tp.Shutdown(context.Background()) }()
	adapter, err := telemetry.New(telemetry.Options{TracerProvider: tp})
	require.NoError(t, err)
	failure := errors.New("private database detail")
	h := adapter.Handler("orders", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		err := adapter.TraceDependency(r.Context(), "cache.orders.read", func(ctx context.Context) error {
			require.True(t, trace.SpanContextFromContext(ctx).IsValid())
			return nil
		})
		require.NoError(t, err)
		err = adapter.TraceDependency(r.Context(), "sql.orders.find", func(context.Context) error { return failure })
		require.ErrorIs(t, err, failure)
		w.WriteHeader(204)
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/orders", nil))
	spans := rec.Ended()
	require.Len(t, spans, 3)
	for _, span := range spans[:2] {
		require.Equal(t, spans[2].SpanContext().TraceID(), span.SpanContext().TraceID())
		require.Equal(t, spans[2].SpanContext().SpanID(), span.Parent().SpanID())
		require.Empty(t, span.Events())
		require.Empty(t, span.Status().Description)
		require.Empty(t, span.Attributes())
	}
	require.Equal(t, codes.Error, spans[1].Status().Code)
	require.Error(t, adapter.TraceDependency(t.Context(), "SELECT private", func(context.Context) error { return nil }))
	require.Panics(t, func() {
		_ = adapter.TraceDependency(t.Context(), "cache.panic", func(context.Context) error { panic("private") })
	})
	require.Len(t, rec.Ended(), 4)
	require.Equal(t, codes.Error, rec.Ended()[3].Status().Code)
}
