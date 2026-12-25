package openapi_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/openapi"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/optional"
	"github.com/maxtanforge/go-frame/pagination"
	"github.com/stretchr/testify/require"
)

type list struct {
	router.Meta `method:"GET" path:"/{id}" operationId:"item.list" summary:"列表"`
	ID          string `path:"id"`
	pagination.Input
	Sort string `query:"sort" d:"private-default"`
}
type patch struct {
	router.Meta `method:"PATCH" path:"/{id}" operationId:"item.edit" status:"204"`
	ID          string `path:"id"`
	Body        struct {
		Items []struct {
			Count optional.Field[int] `json:"count" nullable:"true" input:"accept=string"`
		} `json:"items" v:"present"`
	}
}
type download struct {
	router.Meta `method:"GET" path:"/file" operationId:"item.file"`
}
type row struct {
	Name   string `json:"name"`
	Secret string `json:"-"`
}
type handler struct{}

func (*handler) List(context.Context, *list) (pagination.Page[row], error) { panic("schema only") }
func (*handler) Patch(context.Context, *patch) error                       { panic("schema only") }
func (*handler) File(context.Context, *download) (respond.File, error)     { panic("schema only") }

func TestDocument(t *testing.T) {
	g := endpoint.NewGroup("/items").Labels(router.Labels{"private": "internal-value"})
	require.NoError(t, g.Bind(new(handler)))
	group, err := g.Build()
	require.NoError(t, err)
	r, err := router.NewDeclared(nil, router.DeclaredOptions{Groups: []router.Group{group}})
	require.NoError(t, err)
	opt := openapi.Options{Title: "Catalog", Version: "v1", OperationIDs: []string{"item.list", "item.edit"}}
	raw, err := openapi.Generate(r, opt)
	require.NoError(t, err)
	again, err := openapi.Generate(r, opt)
	require.NoError(t, err)
	require.Equal(t, raw, again)
	for _, key := range []string{"private-default", "internal-value", "Secret", "item.file", "middleware", "RequestType"} {
		require.NotContains(t, string(raw), key)
	}
	var doc struct {
		Version string `json:"openapi"`
		Paths   map[string]map[string]struct {
			Parameters []struct {
				Name     string
				Required bool
				Schema   map[string]any
			}
			Responses  map[string]map[string]any
			Body       json.RawMessage   `json:"requestBody"`
			Pagination pagination.Policy `json:"x-pagination"`
		}
	}
	require.NoError(t, json.Unmarshal(raw, &doc))
	require.Equal(t, "3.1.1", doc.Version)
	path := doc.Paths["/items/v1/{id}"]
	get := path["get"]
	require.Len(t, get.Parameters, 4)
	require.True(t, get.Parameters[0].Required)
	require.Equal(t, "size", get.Parameters[2].Name)
	require.EqualValues(t, 100, get.Parameters[2].Schema["maximum"])
	require.Equal(t, pagination.DefaultPolicy(), get.Pagination)
	require.Contains(t, get.Responses["200"], "content")
	require.Contains(t, string(raw), `"records"`)
	require.Contains(t, string(raw), `"name":{"type":"string"}`)
	edit := path["patch"]
	require.NotContains(t, edit.Responses["204"], "content")
	require.Contains(t, string(edit.Body), `"required":["items"]`)
	require.Contains(t, string(edit.Body), `"count":{"anyOf"`)
	require.Contains(t, string(edit.Body), `"type":"null"`)
	opt.OperationIDs = []string{"item.file"}
	data, err := openapi.Generate(r, opt)
	require.NoError(t, err)
	require.Contains(t, string(data), "*/*")
	opt.FileMediaTypes = map[string]string{"item.file": "application/octet-stream"}
	data, err = openapi.Generate(r, opt)
	require.NoError(t, err)
	require.Contains(t, string(data), "application/octet-stream")
	opt.FileMediaTypes["item.file"] = "invalid"
	_, err = openapi.Generate(r, opt)
	require.Error(t, err)
	opt.FileMediaTypes = nil
	for _, ids := range [][]string{nil, {"unknown"}, {"item.list", "item.list"}} {
		opt.OperationIDs = ids
		data, err = openapi.Generate(r, opt)
		require.Error(t, err)
		require.Nil(t, data)
	}
}

type submitForm struct {
	router.Meta `method:"POST" path:"/{item-id}" operationId:"item.form"`
	ID          string `path:"item-id"`
	Name        string `form:"name" json:"name" v:"required"`
}

func TestFormAndHyphenatedPath(t *testing.T) {
	g := endpoint.NewGroup("/test")
	require.NoError(t, g.Bind(func(context.Context, *submitForm) error { return nil }))
	group, err := g.Build()
	require.NoError(t, err)
	r, err := router.NewDeclared(nil, router.DeclaredOptions{Groups: []router.Group{group}})
	require.NoError(t, err)
	raw, err := openapi.Generate(r, openapi.Options{Title: "items", Version: "v1", OperationIDs: []string{"item.form"}})
	require.NoError(t, err)
	require.Contains(t, string(raw), "application/x-www-form-urlencoded")
	require.Contains(t, string(raw), `"additionalProperties":false`)
	require.Contains(t, string(raw), `"in":"path"`)
}

func TestStrictResponsesAndHandlerSnapshot(t *testing.T) {
	type dynamic struct {
		router.Meta `method:"GET" path:"/dynamic" operationId:"item.dynamic"`
	}
	type nested struct {
		router.Meta `method:"GET" path:"/nested" operationId:"item.nested"`
	}
	g := endpoint.NewGroup("/items")
	require.NoError(t, g.Bind(new(handler)))
	require.NoError(t, g.Bind(func(context.Context, *dynamic) (any, error) { panic("schema only") }))
	require.NoError(t, g.Bind(func(context.Context, *nested) ([]struct{ Value any }, error) { panic("schema only") }))
	group, err := g.Build()
	require.NoError(t, err)
	api, err := router.NewDeclared(nil, router.DeclaredOptions{Groups: []router.Group{group}})
	require.NoError(t, err)
	opts := openapi.Options{Title: "Items", Version: "1", OperationIDs: []string{"item.list", "item.file", "item.edit", "item.dynamic", "item.nested"}}
	raw, err := openapi.Generate(api, opts)
	require.NoError(t, err)
	opts.StrictResponses = true
	h, err := openapi.NewHandler(api, opts)
	require.Nil(t, h)
	require.ErrorContains(t, err, "item.dynamic GET /items/v1/dynamic")
	require.ErrorContains(t, err, "item.nested GET /items/v1/nested")
	opts.AllowDynamicResponses = []string{"not.selected"}
	_, err = openapi.Generate(api, opts)
	require.Error(t, err)
	opts.AllowDynamicResponses = []string{"item.dynamic", "item.nested"}
	h, err = openapi.NewHandler(api, opts)
	require.NoError(t, err)
	opts.OperationIDs[0] = "unknown"
	for _, method := range []string{"GET", "HEAD", "POST", "GET"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, "/", nil))
		if method == "POST" {
			require.Equal(t, 405, w.Code)
			continue
		}
		require.Equal(t, 200, w.Code)
		require.Equal(t, strconv.Itoa(len(raw)), w.Header().Get("Content-Length"))
		if method == "GET" {
			require.Equal(t, raw, w.Body.Bytes())
		} else {
			require.Empty(t, w.Body.String())
		}
	}
}
