package greetinghttp

import (
	"example.com/service/internal/greeting"
	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/router"
	operationhttp "github.com/maxtanforge/go-frame/telemetry/operation/http"
)

// Routes compiles the feature without changing the bootstrap registration contract.
func Routes(service greeting.Service) ([]router.Route, error) {
	g := endpoint.NewGroup("").WithoutVersion().Operation(operationhttp.Metadata{Mode: operationhttp.Enabled})
	if err := g.Bind(Handler{service: service}.Greet); err != nil {
		return nil, err
	}
	group, err := g.BuildNamed("greeting")
	if err != nil {
		return nil, err
	}
	return group.Routes, nil
}
