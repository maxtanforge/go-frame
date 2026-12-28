package openapi_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/httperror"
	"github.com/maxtanforge/go-frame/http/openapi"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/stretchr/testify/require"
)

func TestBusinessErrors(t *testing.T) {
	g := endpoint.NewGroup("/items")
	require.NoError(t, g.Bind(new(handler)))
	group, err := g.Build()
	require.NoError(t, err)
	api, err := router.NewDeclared(nil, router.DeclaredOptions{Groups: []router.Group{group}})
	require.NoError(t, err)
	m, err := httperror.NewMapper(
		httperror.Rule{Target: errors.New("private row"), Status: 404, Message: "missing"},
		httperror.Rule{Target: errors.New("private state"), Status: 400, Code: 40001, Message: "state"},
		httperror.Rule{Target: errors.New("private action"), Status: 400, Code: 40002, Message: "action"},
	)
	require.NoError(t, err)
	head := catalog{{Method: "HEAD", Path: "/item", Contract: &router.Contract{
		OperationID: "head", RequestType: reflect.TypeFor[list](), Status: 200,
	}}}
	headDoc, err := openapi.Generate(head, openapi.Options{Title: "items", Version: "1", OperationIDs: []string{"head"},
		ErrorEnvelope: true, BusinessErrors: map[string]*httperror.Mapper{"head": m}})
	require.ErrorContains(t, err, "HEAD")
	require.Nil(t, headDoc)

	options := openapi.Options{Title: "items", Version: "1", OperationIDs: []string{"item.list", "item.edit"},
		ErrorEnvelope: true, BusinessErrors: map[string]*httperror.Mapper{"item.edit": m}}
	doc, err := openapi.Generate(api, options)
	require.NoError(t, err)
	require.NotContains(t, string(doc), "private")
	var schema struct {
		Paths map[string]map[string]struct {
			Responses map[string]struct {
				Codes   json.RawMessage `json:"x-business-errors"`
				Content json.RawMessage `json:"content"`
			} `json:"responses"`
		} `json:"paths"`
	}
	require.NoError(t, json.Unmarshal(doc, &schema))
	path := schema.Paths["/items/v1/{id}"]
	require.Empty(t, path["get"].Responses["400"].Codes)
	require.NotContains(t, path["get"].Responses, "404")
	patch := path["patch"].Responses
	require.JSONEq(t, `[{"code":404,"message":"missing"}]`, string(patch["404"].Codes))
	require.JSONEq(t, `[{"code":40001,"message":"state"},{"code":40002,"message":"action"}]`, string(patch["400"].Codes))
	for _, status := range []string{"400", "404"} {
		require.Contains(t, string(patch[status].Content), "#/components/schemas/Error")
	}
	for _, tc := range []struct {
		envelope bool
		id       string
		mapper   *httperror.Mapper
	}{
		{false, "item.edit", m}, {true, "item.file", m}, {true, "item.edit", nil}, {true, "item.edit", &httperror.Mapper{}},
	} {
		options.ErrorEnvelope = tc.envelope
		options.BusinessErrors = map[string]*httperror.Mapper{tc.id: tc.mapper}
		doc, err := openapi.Generate(api, options)
		require.Error(t, err)
		require.Nil(t, doc)
	}
}
