package greeting

import (
	"github.com/maxtanforge/go-frame/http/binding"
	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/request"
	"github.com/maxtanforge/go-frame/http/router"
	operationhttp "github.com/maxtanforge/go-frame/telemetry/operation/http"
)

// Routes compiles the feature without changing the bootstrap registration contract.
func Routes(service Service) ([]router.Route, error) {
	g := endpoint.NewGroup("").WithoutVersion().Operation(operationhttp.Metadata{Mode: operationhttp.Enabled})
	// Keep the greeting contract stable across framework versions with different defaults.
	g.Binding(binding.Options{Limits: request.Options{IgnoreUnknown: true}})
	if err := g.Bind(Handler{service: service}.Greet); err != nil {
		return nil, err
	}
	group, err := g.BuildNamed("greeting")
	if err != nil {
		return nil, err
	}
	return group.Routes, nil
}
