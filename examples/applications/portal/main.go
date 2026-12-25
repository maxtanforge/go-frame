// Command portal serves an embedded page and a versioned API on one listener.
package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"time"

	"github.com/maxtanforge/go-frame/app"
	"github.com/maxtanforge/go-frame/examples/applications/portal/internal/report"
	"github.com/maxtanforge/go-frame/health"
	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/middleware"
	"github.com/maxtanforge/go-frame/http/openapi"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/http/server"
	"github.com/maxtanforge/go-frame/http/site"
	"github.com/maxtanforge/go-frame/telemetry/logger"
	"github.com/maxtanforge/go-frame/telemetry/operation"
	operationhttp "github.com/maxtanforge/go-frame/telemetry/operation/http"
	"github.com/maxtanforge/go-frame/telemetry/redact"
)

//go:embed web
var assets embed.FS

func portal(lg *slog.Logger, p *redact.Policy) (http.Handler, []app.Hook, error) {
	rec, err := operationhttp.New(operation.NewSlogSink(lg), operationhttp.Options{Redaction: p})
	if err != nil {
		return nil, nil, err
	}
	root := endpoint.NewGroup("/api")
	hooks, err := app.RegisterModules(app.Module{Hook: app.Hook{Name: "reports"}, Register: func() error {
		return report.Register(root)
	}})
	if err != nil {
		return nil, nil, err
	}
	group, err := root.BuildNamed("reports")
	if err != nil {
		return nil, nil, err
	}
	checker, err := health.New(health.Options{})
	if err != nil {
		return nil, nil, err
	}
	api, err := router.NewDeclared(lg, router.DeclaredOptions{Router: router.Options{Health: checker, AccessLog: middleware.AccessPolicy{SlowThreshold: time.Second}}, Groups: []router.Group{group}, Operations: rec})
	if err != nil {
		return nil, nil, err
	}
	files, err := fs.Sub(assets, "web")
	if err != nil {
		return nil, nil, err
	}
	spec, err := openapi.NewHandler(api, openapi.Options{
		Title: "报表", Version: "1.0.0", StrictResponses: true, ErrorEnvelope: true,
		OperationIDs:   []string{"report.preview", "report.download"},
		FileMediaTypes: map[string]string{"report.download": "text/plain"},
	})
	if err != nil {
		return nil, nil, err
	}
	pages := http.NewServeMux()
	pages.Handle("GET /openapi.json", spec)
	pages.Handle("GET /{$}", http.FileServerFS(files))
	h, err := site.New(site.Options{API: api, Prefixes: []string{"/api"}, Site: pages})
	return h, hooks, err
}

func run(ctx context.Context) error {
	p, err := redact.New(redact.Rule{Path: "reference", Suffix: 2})
	if err != nil {
		return err
	}
	h, hooks, err := portal(logger.New(logger.Options{Format: "json", Redaction: p}), p)
	if err != nil {
		return err
	}
	svc := server.New("127.0.0.1:8080", h)
	application, err := app.New(svc, app.Options{Hooks: hooks, ShutdownTimeout: 5 * time.Second})
	if err != nil {
		return err
	}
	return application.Run(ctx)
}
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := run(ctx)
	stop()
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
