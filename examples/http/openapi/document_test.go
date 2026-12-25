package document

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/maxtanforge/go-frame/examples/http/download"
	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/stretchr/testify/require"
)

func TestStockSpec(t *testing.T) {
	type internalReq struct {
		router.Meta `method:"GET" path:"/internal" operationId:"stock.internal"`
	}
	walk := download.Walk(func(context.Context, func(int64, int64) error) error { return nil })
	g := endpoint.NewGroup("/stock")
	require.NoError(t, g.BindMethods(walk.Export, func(context.Context, *internalReq) error { return nil }))
	group, err := g.Build()
	require.NoError(t, err)
	api, err := router.NewDeclared(nil, router.DeclaredOptions{Groups: []router.Group{group}})
	require.NoError(t, err)
	doc, err := StockSpec(api)
	require.NoError(t, err)
	w := httptest.NewRecorder()
	doc.ServeHTTP(w, httptest.NewRequest("GET", "/openapi.json", nil))
	require.Equal(t, 200, w.Code)
	require.Contains(t, w.Body.String(), "/stock/v1/export")
	require.Contains(t, w.Body.String(), "text/csv")
	require.NotContains(t, w.Body.String(), "internal")
}
