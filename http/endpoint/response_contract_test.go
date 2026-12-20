package endpoint_test

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/openapi"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/stretchr/testify/require"
)

func callEndpoint(t *testing.T, api http.Handler, method, url, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api/v1/"+url, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	api.ServeHTTP(w, req)
	t.Log(w.Code, w.Body.String())
	return w
}
func TestEmbeddedGETUsesQuery(t *testing.T) {
	type Filter struct {
		Status string `json:"status"`
	}
	type dto struct {
		router.Meta `method:"GET" path:"/search"`
		Filter
	}
	api := buildAPI(t, endpoint.NewGroup("/api"), func(_ context.Context, in *dto) (string, error) { return in.Status, nil }, nil)
	w := callEndpoint(t, api, "GET", "search?status=ok", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"data":"ok"`) {
		t.Error("embedded GET filter no longer reads query")
	}
}
func TestRejectQueryFieldInBody(t *testing.T) {
	type dto struct {
		router.Meta `method:"PATCH" path:"/{id}"`
		ID          string `path:"id"`
		Body        struct {
			Name string `query:"q"`
		}
	}
	require.ErrorContains(t, endpoint.NewGroup("/api").Bind(func(context.Context, *dto) error { return nil }), "Name")
}
func TestMarshalFallbackCode(t *testing.T) {
	type dto struct {
		router.Meta `method:"GET" path:"/test"`
	}
	var ev respond.ErrorEvent
	api := buildAPI(t, endpoint.NewGroup("/api"), func(context.Context, *dto) (float64, error) { return math.NaN(), nil }, &respond.ErrorPolicy{OnError: func(_ context.Context, e respond.ErrorEvent) { ev = e }})
	w := callEndpoint(t, api, "GET", "test", "")
	t.Logf("%+v", ev)
	require.Equal(t, 500, w.Code)
	require.Equal(t, 500, ev.Code)
}
func TestInterceptorMissingInt(t *testing.T) {
	type dto struct {
		router.Meta `method:"GET" path:"/test"`
	}
	g := endpoint.NewGroup("/api").Intercept(func(endpoint.Handler) endpoint.Handler {
		return func(context.Context, any) (any, error) { return nil, nil }
	})
	api := buildAPI(t, g, func(context.Context, *dto) (int, error) { return 9, nil }, nil)
	require.Equal(t, 500, callEndpoint(t, api, "GET", "test", "").Code)
}
func TestDefaultDoesNotImplyNullable(t *testing.T) {
	type dto struct {
		router.Meta `method:"POST" path:"/test" operationId:"item.test"`
		Name        *string `json:"name" d:"ok" v:"required"`
	}
	api := buildAPI(t, endpoint.NewGroup("/api"), func(_ context.Context, in *dto) (*string, error) { return in.Name, nil }, nil)
	raw, err := openapi.Generate(api, openapi.Options{Title: "Review", Version: "1", OperationIDs: []string{"item.test"}})
	if err != nil {
		t.Fatal(err)
	}
	require.NotContains(t, string(raw), `"name":{"anyOf"`)
	callEndpoint(t, api, "POST", "test", "{}")
	w := callEndpoint(t, api, "POST", "test", `{"name":null}`)
	require.Equal(t, 400, w.Code)
}
