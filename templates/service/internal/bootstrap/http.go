package bootstrap

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"time"

	"example.com/service/internal/greeting"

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

func handler(s settings, lg *slog.Logger, checker *health.Checker, deps dependencies, extra ...router.Route) (http.Handler, error) {
	api, err := compileRoutes(s, lg, checker, deps, extra...)
	if err != nil {
		return nil, err
	}
	// Recording starts disabled. Matched operations can opt in.
	return operationhttp.With(operationhttp.Metadata{Mode: operationhttp.Disabled})(api), nil
}

func compileRoutes(s settings, lg *slog.Logger, checker *health.Checker, deps dependencies, extra ...router.Route) (*router.Declared, error) {
	ids, err := id.NewSnowflake(s.Framework.ID.Node)
	if err != nil {
		return nil, err
	}
	resolver, err := request.NewClientIPResolver(s.TrustedProxies)
	if err != nil {
		return nil, err
	}
	recorder, err := operationhttp.New(operation.NewSlogSink(lg), operationhttp.Options{
		Redaction: s.redaction,
		Request: operationhttp.RequestOptions{
			Query: operationhttp.Disabled, Params: operationhttp.Disabled, Body: operationhttp.Disabled,
		},
	})
	if err != nil {
		return nil, err
	}
	opts := router.Options{
		Timeout: s.Framework.HTTP.Timeout, Health: checker, QuietHealth: true,
		Trace:      []trace.Option{trace.WithSnowflake(ids)},
		Middleware: []func(http.Handler) http.Handler{resolver.Middleware},
	}
	var requests *metric.RequestRecorder
	if s.MetricsEnabled {
		requests, err = metric.NewRequestRecorder(metric.Options{})
		if err != nil {
			return nil, err
		}
		opts.OnRequest = func(ctx context.Context, e middleware.RequestEvent) {
			if err := requests.ObserveHTTP(ctx, metric.Observation{Route: e.Route, Method: e.MetricMethod, DurationMS: float64(e.Duration) / float64(time.Millisecond)}, e.Status); err != nil {
				lg.ErrorContext(ctx, "record request metric", "error", err)
			}
		}
	}
	routes, err := composeFeatures(s.Greeting)
	if err != nil {
		return nil, err
	}
	routes = append(routes, extra...)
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
		routes = append(routes, router.Route{
			Method: http.MethodGet, Path: "/metrics",
			Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "text/plain; version=0.0.4")
				_, _ = io.WriteString(w, requests.Prometheus()+resources.Prometheus())
			}),
		})
	}
	return router.NewDeclared(lg, router.DeclaredOptions{
		Router: opts, Routes: routes, Operations: recorder,
	})
}

func composeFeatures(cfg greetingSettings) ([]router.Route, error) {
	// Greeting requires no infrastructure. New features receive their concrete
	// dependencies here; see README for database/cache injection.
	service := greeting.Service{Prefix: cfg.Prefix}
	return greeting.Routes(service)
}
