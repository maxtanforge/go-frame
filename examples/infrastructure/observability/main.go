// Observability demonstrates explicit SDK ownership without an external collector.
package main

import (
	"context"
	"errors"
	"io"
	"log"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/maxtanforge/go-frame/app"
	httpclient "github.com/maxtanforge/go-frame/http/client"
	"github.com/maxtanforge/go-frame/http/middleware"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/http/server"
	"github.com/maxtanforge/go-frame/identity"
	"github.com/maxtanforge/go-frame/telemetry/metric"
	metricotel "github.com/maxtanforge/go-frame/telemetry/metric/otel"
	"github.com/maxtanforge/go-frame/telemetry/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/stdout/stdoutmetric"
	"go.opentelemetry.io/otel/exporters/stdout/stdouttrace"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// listenAddress is fixed so the refresh endpoint can call back into this
// process through the traced client.
const listenAddress = "127.0.0.1:3001"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx)
	stop()
	if err != nil {
		slog.Error("observability example stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) (runErr error) {
	meta, err := identity.New(identity.Options{Service: "observability", Version: "dev", Environment: "dev", InstanceID: os.Getenv("INSTANCE_ID")})
	if err != nil {
		return err
	}
	adapter, recorder, shutdown, err := newTelemetry(meta, os.Stdout)
	if err != nil {
		return err
	}
	stopped := false
	stopTelemetry := func(ctx context.Context) error { stopped = true; return shutdown(ctx) }
	// Covers failures before App takes ownership, including cancellation before
	// the first hook starts. Logging remains available throughout cleanup.
	defer func() {
		if !stopped {
			cleanup, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			runErr = errors.Join(runErr, stopTelemetry(cleanup))
		}
	}()
	base := slog.NewJSONHandler(os.Stderr, nil)
	lg := slog.New(telemetry.LogHandler(base.WithAttrs(meta.Attrs())))
	resources, err := metric.NewResourceRecorder()
	if err != nil {
		return err
	}
	// Outbound requests carry the W3C context of the inbound call: the client's
	// transport is wrapped by the serving adapter once, at construction.
	refresh, err := adapter.NewDependency("http.orders.refresh")
	if err != nil {
		return err
	}
	upstream, err := newUpstreamClient(adapter)
	if err != nil {
		return err
	}
	routes := router.New(lg, router.Options{
		RedactPath: func(r *http.Request) bool { return strings.HasPrefix(r.URL.Path, "/orders/") },
		Middleware: []func(http.Handler) http.Handler{telemetry.Route},
		// 双写:本地定桶直方图 + otel 导出;网关从 /metrics 抓取文本格式。
		OnRequest: func(ctx context.Context, e middleware.RequestEvent) {
			if err := recorder.ObserveHTTP(ctx, metric.Observation{Route: e.Route, Method: e.MetricMethod, DurationMS: float64(e.Duration.Microseconds()) / 1000}, e.Status); err != nil {
				lg.ErrorContext(ctx, "record request metric", "error", err)
			}
		},
	})
	routes.Get("/metrics", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		_, _ = io.WriteString(w, recorder.Prometheus()+resources.Prometheus())
	})
	registerOrderRoutes(routes, lg, refresh, upstream, "http://"+listenAddress)
	// NewWithOptions routes net/http's internal errors (timeouts, protocol
	// errors) into the structured logger instead of the standard log package.
	errorLog := log.New(slogWriter{lg}, "", 0)
	service, err := server.NewWithOptions(listenAddress, adapter.Handler(meta.Service, routes), server.Options{ErrorLog: errorLog})
	if err != nil {
		return err
	}
	application, err := app.New(service, app.Options{
		ShutdownTimeout: 10 * time.Second, CleanupReserve: 2 * time.Second,
		// First hook stops last: the client closes its idle connections before
		// the tracer provider flushes. Register database/client hooks after it.
		Hooks: []app.Hook{
			{Name: "telemetry", Stop: stopTelemetry},
			{Name: "upstream", Stop: func(context.Context) error { upstream.CloseIdleConnections(); return nil }},
		},
	})
	if err != nil {
		return err
	}
	lg.Info("listening", "address", listenAddress)
	return application.Run(ctx)
}

func registerOrderRoutes(routes chi.Router, lg *slog.Logger, refresh *telemetry.Dependency, upstream *httpclient.Client, upstreamURL string) {
	// Ordinary handlers return data through respond.Adapter; only text output
	// such as /metrics writes the response directly.
	routes.Get("/orders/{id}", respond.Adapter(func(_ http.ResponseWriter, r *http.Request) (any, error) {
		lg.InfoContext(r.Context(), "order example handled")
		return map[string]string{"status": "ok"}, nil
	}))
	// The logical operation includes body decoding. The transport still owns
	// the client span and propagates the child context to the upstream.
	routes.Get("/orders/{id}/refresh", respond.Adapter(func(_ http.ResponseWriter, r *http.Request) (any, error) {
		endpoint := upstreamURL + "/orders/" + url.PathEscape(r.PathValue("id"))
		var response struct {
			Data map[string]string `json:"data"`
		}
		err := refresh.Run(r.Context(), func(child context.Context) error {
			return httpclient.DoJSON(child, upstream, http.MethodGet, endpoint, nil, &response)
		})
		if err != nil {
			return nil, err
		}
		return response.Data, nil
	}))
}

// newUpstreamClient builds an outbound client whose transport is wrapped by the
// serving adapter: calls propagate the W3C trace context and are exported as
// client spans under the inbound server span.
func newUpstreamClient(adapter *telemetry.Adapter) (*httpclient.Client, error) {
	return httpclient.New(httpclient.Options{Timeout: 5 * time.Second, WrapTransport: adapter.Transport})
}

// newTelemetry returns an explicit adapter and an idempotent SDK shutdown.
// It installs no global providers. Production deployments can replace the stdout
// exporters with OTLP exporters while retaining this ownership and budget model.
func newTelemetry(meta identity.Metadata, output io.Writer) (*telemetry.Adapter, *metric.RequestRecorder, func(context.Context) error, error) {
	writer := &lockedWriter{writer: output}
	traceExporter, err := stdouttrace.New(stdouttrace.WithWriter(writer))
	if err != nil {
		return nil, nil, nil, err
	}
	metricExporter, err := stdoutmetric.New(stdoutmetric.WithWriter(writer))
	if err != nil {
		return nil, nil, nil, errors.Join(err, traceExporter.Shutdown(context.Background()))
	}
	res := resource.NewSchemaless(
		attribute.String("service.name", meta.Service),
		attribute.String("service.version", meta.Version),
		attribute.String("service.instance.id", meta.InstanceID),
		attribute.String("deployment.environment.name", meta.Environment),
	)
	tp := sdktrace.NewTracerProvider(sdktrace.WithResource(res),
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(0.1))),
		sdktrace.WithBatcher(traceExporter))
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithResource(res),
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metricExporter, sdkmetric.WithInterval(5*time.Second))))
	var once sync.Once
	var stopErr error
	shutdown := func(ctx context.Context) error {
		once.Do(func() { stopErr = errors.Join(tp.Shutdown(ctx), mp.Shutdown(ctx)) })
		return stopErr
	}
	adapter, err := telemetry.New(telemetry.Options{TracerProvider: tp, MeterProvider: mp})
	if err != nil {
		cleanup, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		return nil, nil, nil, errors.Join(err, shutdown(cleanup))
	}
	recorder, err := metricotel.NewRequestRecorder(mp.Meter("frame"), metric.Options{})
	if err != nil {
		cleanup, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		return nil, nil, nil, errors.Join(err, shutdown(cleanup))
	}
	return adapter, recorder, shutdown, nil
}

// Both exporters may write concurrently. Keep each JSON export write intact.
type lockedWriter struct {
	mu     sync.Mutex
	writer io.Writer
}

func (w *lockedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.writer.Write(p)
}

// slogWriter forwards net/http's internal error log lines to slog at WARN.
type slogWriter struct{ lg *slog.Logger }

func (w slogWriter) Write(p []byte) (int, error) {
	w.lg.Warn("http server", "detail", strings.TrimRight(string(p), "\n"))
	return len(p), nil
}
