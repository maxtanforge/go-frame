package openapi_test

import (
	"reflect"
	"testing"

	"github.com/maxtanforge/go-frame/http/openapi"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/stretchr/testify/require"
)

type catalog []router.RoutePolicy

func (c catalog) Policies() []router.RoutePolicy { return c }
func (c catalog) Describe(...string) ([]router.Description, error) {
	var ds []router.Description
	for _, p := range c {
		ds = append(ds, router.Description{Method: p.Method, Path: p.Path, OperationID: p.Contract.OperationID})
	}
	return ds, nil
}

func TestInvalidCatalogNeverReturnsPartialDocument(t *testing.T) {
	pathParam := router.Parameter{Source: "path", Name: "id", WireType: reflect.TypeFor[string]()}
	for _, tc := range []struct {
		name, method, path string
		param              router.Parameter
	}{
		{"unsupported method", "CONNECT", "/x/{id}", pathParam},
		{"duplicate operation", "GET", "/items/{id}", pathParam},
		{"ambiguous shape", "POST", "/items/{key}", router.Parameter{Source: "path", Name: "key", WireType: reflect.TypeFor[string]()}},
		{"regex", "GET", "/x/{id:[0-9]+}", pathParam},
		{"missing binding", "GET", "/x/{other}", pathParam},
		{"unused binding", "GET", "/x", pathParam},
		{"missing type", "POST", "/x", router.Parameter{Name: "name", Source: "json"}},
		{"missing parent", "POST", "/x", router.Parameter{Name: "user.name", Source: "json", WireType: reflect.TypeFor[string]()}},
		{"wrong source", "POST", "/x", router.Parameter{Name: "name", Source: "form", WireType: reflect.TypeFor[string]()}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := catalog{
				{Method: "GET", Path: "/items/{id}", Contract: &router.Contract{
					OperationID: "first", RequestType: reflect.TypeFor[list](), Status: 200, Parameters: []router.Parameter{pathParam},
				}},
				{Method: tc.method, Path: tc.path, Contract: &router.Contract{
					OperationID: "second", RequestType: reflect.TypeFor[patch](), Status: 204, BodySource: "json", Parameters: []router.Parameter{tc.param},
				}},
			}
			o := openapi.Options{Title: "Catalog", Version: "1", OperationIDs: []string{"first", "second"}}
			raw, err := openapi.Generate(c, o)
			require.Error(t, err)
			require.Nil(t, raw)
		})
	}
}
