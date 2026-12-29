package openapi_test

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/openapi"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/stretchr/testify/require"
)

type fixedAmount struct{ Private string }

func (fixedAmount) MarshalJSON() ([]byte, error) { panic("schema must never invoke the encoder") }

type textPrice uint64

func (textPrice) MarshalText() ([]byte, error) { panic("unexpected text encoder call") }

type stage int

func (stage) EnumValues() []stage { return []stage{0, 2} }

type invalidStage string

func (invalidStage) EnumValues() []invalidStage { return []invalidStage{"x", "x"} }

type invoice struct {
	Amount  *fixedAmount `json:"amount"`
	Stage   stage        `json:"stage"`
	History []*stage     `json:"history"`
	Encoded stage        `json:"encoded,string"`
}

func TestResponseDeclarations(t *testing.T) {
	g := endpoint.NewGroup("/shop")
	require.NoError(t, g.Bind(func(context.Context, *list) ([]invoice, error) { panic("schema only") }))
	group, err := g.Build()
	require.NoError(t, err)
	api, err := router.NewDeclared(nil, router.DeclaredOptions{Groups: []router.Group{group}})
	require.NoError(t, err)
	opts := openapi.Options{Title: "Invoices", Version: "1", OperationIDs: []string{"item.list"}, StrictResponses: true, IncludeEnums: true}
	_, err = openapi.Generate(api, opts)
	require.ErrorContains(t, err, "[].amount")
	amount := reflect.TypeFor[fixedAmount]()
	status := reflect.TypeFor[stage]()
	opts.ResponseScalars = map[reflect.Type]string{amount: "string"}
	raw, err := openapi.Generate(api, opts)
	require.NoError(t, err)
	require.NotContains(t, string(raw), `"enum"`)
	opts.ResponseEnums = []reflect.Type{status}
	raw, err = openapi.Generate(api, opts)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "Private")
	require.Contains(t, string(raw), `"amount":{"anyOf":[{"type":"string"},{"type":"null"}]}`)
	require.Contains(t, string(raw), `"stage":{"enum":[0,2],"type":"integer"}`)
	require.Contains(t, string(raw), `"items":{"anyOf":[{"enum":[0,2],"type":"integer"},{"type":"null"}]}`)
	require.Contains(t, string(raw), `"encoded":{"type":"string"}`)
	for _, bad := range [][]reflect.Type{{nil}, {status, status}, {amount}, {reflect.TypeFor[invalidStage]()}, {reflect.TypeFor[*stage]()}, {reflect.TypeFor[int]()}} {
		opts.ResponseEnums = bad
		data, err := openapi.Generate(api, opts)
		require.Error(t, err)
		require.Nil(t, data)
	}
	opts.ResponseEnums = []reflect.Type{status}
	opts.IncludeEnums = false
	_, err = openapi.Generate(api, opts)
	require.Error(t, err)
	opts.ResponseEnums = nil
	for _, bad := range []reflect.Type{nil, reflect.TypeFor[textPrice](), status, reflect.TypeFor[*fixedAmount](), reflect.TypeFor[any](), reflect.TypeFor[json.RawMessage](), reflect.TypeFor[time.Time](), reflect.TypeFor[respond.MillisTime]()} {
		opts.ResponseScalars = map[reflect.Type]string{bad: "number"}
		_, err = openapi.Generate(api, opts)
		require.Error(t, err)
	}
	opts.ResponseScalars = map[reflect.Type]string{amount: "object"}
	_, err = openapi.Generate(api, opts)
	require.Error(t, err)
}
