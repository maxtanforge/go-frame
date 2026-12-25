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
	"reflect"
	"time"

	"github.com/maxtanforge/go-frame/app"
	"github.com/maxtanforge/go-frame/health"
	"github.com/maxtanforge/go-frame/http/binding"
	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/middleware"
	"github.com/maxtanforge/go-frame/http/openapi"
	"github.com/maxtanforge/go-frame/http/request"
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
	Reference   string `json:"reference" v:"required"`
	Filters     string `json:"filters" input:"accept=json,null=omit"`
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
func (*reports) Download(context.Context, *downloadReq) (respond.GeneratedFile, error) {
	return respond.GeneratedFile{
		Name: "示例.txt", ContentType: "text/plain; charset=utf-8",
		Write: func(_ context.Context, w io.Writer) error {
			_, err := io.WriteString(w, "example\n")
			return err
		},
	}, nil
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
	// The report group accepts numeric references without a float64 round trip.
	inputs := request.Options{}.WithInput(func(src request.Source, field reflect.StructField) request.InputRule {
		if src == request.JSON && field.Name == "Reference" && field.Type.Kind() == reflect.String {
			return request.InputRule{Input: "trim,accept=integer"}
		}
		return request.InputRule{}
	})
	root := endpoint.NewGroup("/api")
	hooks, err := app.RegisterModules(app.Module{Hook: app.Hook{Name: "reports"}, Register: func() error {
		h := &reports{}
		reports := root.Group("/reports").Name("报表").Use(noCache)
		reports.AccessLog(router.RouteLog{SlowThreshold: 2 * time.Second})
		return reports.Binding(binding.Options{Limits: inputs}).BindMethods(h.Preview, h.Download)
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
