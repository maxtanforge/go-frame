package category

import (
	"errors"

	"github.com/maxtanforge/go-frame/examples/applications/api/internal/category/domain"
	"github.com/maxtanforge/go-frame/http/binding"
	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/request"
	"github.com/maxtanforge/go-frame/http/router"
	operationhttp "github.com/maxtanforge/go-frame/telemetry/operation/http"
)

// CRUDRoutes keeps the original unversioned public paths. The operation
// action is derived from each DTO's operationId.
func CRUDRoutes(catalog *domain.Catalog) ([]router.Route, error) {
	if catalog == nil {
		return nil, errors.New("category catalog required")
	}
	h := Handler{service: catalog.Service(), catalog: catalog, create: catalog.Create}
	g := endpoint.NewGroup("").WithoutVersion().RequireAuth()
	g.Operation(operationhttp.Metadata{ResourceType: "category"})
	// The previous path-only detail handler accepted cache-busting query
	// parameters. Keep that exception local to this read operation.
	detail := g.With().Binding(binding.Options{Limits: request.Options{IgnoreUnknown: true}})
	if err := detail.Bind(h.Detail); err != nil {
		return nil, err
	}
	if err := g.BindMethods(h.Patch, h.Delete); err != nil {
		return nil, err
	}
	g.Operation(operationhttp.Metadata{ResourceType: "book"})
	if err := g.Bind(h.List); err != nil {
		return nil, err
	}
	if err := g.With(recordParent).Bind(h.Create); err != nil {
		return nil, err
	}
	group, err := g.BuildNamed("categories")
	if err != nil {
		return nil, err
	}
	return group.Routes, nil
}
