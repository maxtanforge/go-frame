package bootstrap

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"time"

	"example.com/service/internal/greeting"
	greetinghttp "example.com/service/internal/greeting/http"
	"github.com/go-chi/chi/v5"
	"github.com/maxtanforge/go-frame/health"
	"github.com/maxtanforge/go-frame/http/middleware"
	"github.com/maxtanforge/go-frame/http/request"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/id"
	"github.com/maxtanforge/go-frame/telemetry/metric"
	metricredis "github.com/maxtanforge/go-frame/telemetry/metric/redis"
	"github.com/maxtanforge/go-frame/telemetry/operation"
	operationhttp "github.com/maxtanforge/go-frame/telemetry/operation/http"
	"github.com/maxtanforge/go-frame/telemetry/trace"
)

func handler(s settings, lg *slog.Logger, checker *health.Checker, ids *id.Snowflake, deps dependencies) (chi.Router, error) {
	resolver, err := request.NewClientIPResolver(s.TrustedProxies)
	if err != nil {
		return nil, err
	}
	recorder, err := operationhttp.New(operation.NewSlogSink(lg), operationhttp.Options{
		Request: operationhttp.RequestOptions{
			Query: operationhttp.Disabled, Params: operationhttp.Disabled, Body: operationhttp.Disabled,
		},
	})
	if err != nil {
		return nil, err
	}
	opts := router.Options{
		Timeout: s.Framework.HTTP.Timeout, Health: checker, QuietHealth: true,
		Trace: []trace.Option{trace.WithSnowflake(ids)},
		Middleware: []func(http.Handler) http.Handler{
			resolver.Middleware,
			operationhttp.With(operationhttp.Metadata{Mode: operationhttp.Disabled}),
			recorder.Middleware,
		},
	}
	var requests *metric.RequestRecorder
	if s.MetricsEnabled {
		requests, err = metric.NewRequestRecorder(metric.Options{})
		if err != nil {
			return nil, err
		}
		// The independently published v0.2.6 recorder exposes latency only.
		observe := func(ctx context.Context, o metric.Observation, _ int) error { return requests.Observe(ctx, o) }
		if current, ok := any(requests).(interface {
			ObserveHTTP(context.Context, metric.Observation, int) error
		}); ok {
			observe = current.ObserveHTTP
		}
		opts.OnRequest = func(ctx context.Context, e middleware.RequestEvent) {
			if err := observe(ctx, metric.Observation{Route: e.Route, Method: e.MetricMethod, DurationMS: float64(e.Duration) / float64(time.Millisecond)}, e.Status); err != nil {
				lg.ErrorContext(ctx, "record request metric", "error", err)
			}
		}
	}
	routes := router.New(lg, opts)
	if requests != nil {
		var pools []metric.PoolSource
		if deps.Database != nil {
			pools = append(pools, metric.SQLPool("database", deps.Database.SQLDB()))
		}
		if deps.Cache != nil {
			pools = append(pools, metricredis.Pool("cache", deps.Cache.Client))
		}
		resources, err := metric.NewResourceRecorder(pools...)
		if err != nil {
			return nil, err
		}
		routes.Get("/metrics", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/plain; version=0.0.4")
			_, _ = io.WriteString(w, requests.Prometheus()+resources.Prometheus())
		})
	}
	if err := composeFeatures(s, routes); err != nil {
		return nil, err
	}
	return routes, nil
}

func composeFeatures(s settings, routes chi.Router) error {
	// Greeting requires no infrastructure. New features receive their concrete
	// dependencies here; see README for database/cache injection.
	service := greeting.Service{Prefix: s.Greeting.Prefix}
	declarations, err := greetinghttp.Routes(service)
	if err != nil {
		return err
	}
	for _, declaration := range declarations {
		routes.With(operationhttp.With(declaration.Operation)).Method(declaration.Method, declaration.Path, declaration.Handler)
	}
	return nil
}
