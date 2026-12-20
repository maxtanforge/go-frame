// Command portal serves an embedded page and a versioned API on one listener.
package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/maxtanforge/go-frame/app"
	"github.com/maxtanforge/go-frame/health"
	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/openapi"
	"github.com/maxtanforge/go-frame/http/respond"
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

type previewReq struct {
	router.Meta `method:"POST" path:"/preview" operationId:"report.preview" summary:"预览"`
	Reference   string `json:"reference" input:"trim,accept=integer" v:"required"`
}
type downloadReq struct {
	router.Meta `method:"GET" path:"/download" operationId:"report.download"`
}
type reports struct{}

func (*reports) Preview(ctx context.Context, in *previewReq) (string, error) {
	if err := operationhttp.SetFields(ctx, map[string]any{"reference": in.Reference}); err != nil {
		return "", err
	}
	return in.Reference, nil
}
func (*reports) Download(context.Context, *downloadReq) (respond.File, error) {
	return respond.File{Name: "示例.txt", ContentType: "text/plain; charset=utf-8", Body: io.NopCloser(strings.NewReader("example\n"))}, nil
}
func noCache(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}
func portal(lg *slog.Logger, p *redact.Policy) (http.Handler, []app.Hook, error) {
	rec, err := operationhttp.New(operation.NewSlogSink(lg), operationhttp.Options{Redaction: p})
	if err != nil {
		return nil, nil, err
	}
	root := endpoint.NewGroup("/api")
	hooks, err := app.RegisterModules(app.Module{Hook: app.Hook{Name: "reports"}, Register: func() error {
		return root.Group("/reports").Name("报表").Use(noCache).Bind(&reports{})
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
	api, err := router.NewDeclared(lg, router.DeclaredOptions{Router: router.Options{Health: checker}, Groups: []router.Group{group}, Operations: rec})
	if err != nil {
		return nil, nil, err
	}
	files, err := fs.Sub(assets, "web")
	if err != nil {
		return nil, nil, err
	}
	spec, err := openapi.Generate(api, openapi.Options{FileMediaTypes: map[string]string{"report.download": "text/plain"}, Title: "报表", Version: "1.0.0", OperationIDs: []string{"report.preview", "report.download"}})
	if err != nil {
		return nil, nil, err
	}
	pages := http.NewServeMux()
	pages.HandleFunc("GET /openapi.json", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(spec)
	})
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
