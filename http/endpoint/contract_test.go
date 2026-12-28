package endpoint_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/maxtanforge/go-frame/http/binding"
	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/httperror"
	"github.com/maxtanforge/go-frame/http/openapi"
	"github.com/maxtanforge/go-frame/http/request"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/optional"
	"github.com/maxtanforge/go-frame/validation"
	"github.com/maxtanforge/go-frame/validation/tags"
	"github.com/stretchr/testify/require"
)

func buildAPI(t *testing.T, g *endpoint.Group, h any, policy *respond.ErrorPolicy) *router.Declared {
	t.Helper()
	require.NoError(t, g.Bind(h))
	group, err := g.Build()
	require.NoError(t, err)
	api, err := router.NewDeclared(nil, router.DeclaredOptions{Router: router.Options{Errors: policy}, Groups: []router.Group{group}})
	require.NoError(t, err)
	return api
}

func TestEmbeddedQuerySource(t *testing.T) {
	type Filter struct {
		Name string `query:"q"`
	}
	type search struct {
		router.Meta `method:"POST" path:"/search"`
		Filter
	}
	api := buildAPI(t, endpoint.NewGroup("/api"), func(_ context.Context, r *search) (string, error) { return r.Name, nil }, nil)
	w := httptest.NewRecorder()
	api.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/search?q=needle", nil))
	require.Equal(t, 200, w.Code)
	require.Contains(t, w.Body.String(), `"data":"needle"`)
	type mixed struct {
		router.Meta `method:"POST" path:"/mixed"`
		Filter
		ID string `json:"id"`
	}
	require.Error(t, endpoint.NewGroup("/api").Bind(func(context.Context, *mixed) error { return nil }))
}

func TestExcludedFormTag(t *testing.T) {
	type form struct {
		router.Meta `method:"POST" path:"/form"`
		Title       string `form:"title" json:"-"`
	}
	require.Error(t, endpoint.NewGroup("/api").Bind(func(context.Context, *form) error { return nil }))
}

func TestPathOnlyQuery(t *testing.T) {
	type byID struct {
		router.Meta `method:"GET" path:"/{id}"`
		ID          string `path:"id"`
	}
	api := buildAPI(t, endpoint.NewGroup("/api"), func(_ context.Context, r *byID) (string, error) { return r.ID, nil }, nil)
	for path, status := range map[string]int{"/api/v1/12": 200, "/api/v1/12?extra=1": 200} {
		w := httptest.NewRecorder()
		api.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		require.Equal(t, status, w.Code)
	}
}

func TestOptionalPresenceAfterOmitEmpty(t *testing.T) {
	type patch struct {
		router.Meta `method:"PATCH" path:"/change" operationId:"patch.change"`
		Name        optional.Field[string] `json:"name" v:"omitempty,present"`
		Note        string                 `json:"note" v:"omitempty,present"`
	}
	api := buildAPI(t, endpoint.NewGroup("/api"), func(context.Context, *patch) error { return nil }, nil)
	for body, status := range map[string]int{`{}`: 400, `{"name":""}`: 200, `{"name":"Ada"}`: 200} {
		req := httptest.NewRequest("PATCH", "/api/v1/change", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		api.ServeHTTP(w, req)
		require.Equal(t, status, w.Code, body)
	}
	raw, err := openapi.Generate(api, openapi.Options{Title: "Test", Version: "1", OperationIDs: []string{"patch.change"}})
	require.NoError(t, err)
	require.Contains(t, string(raw), `"required":["name"]`)
}

func TestOptionalInputContract(t *testing.T) {
	type patchInput struct {
		router.Meta `method:"PATCH" path:"/change" operationId:"user.change"`
		Name        optional.Field[string] `json:"name" v:"required"`
		ID          *string                `json:"id" v:"present"`
	}
	api := buildAPI(t, endpoint.NewGroup("/api"), func(context.Context, *patchInput) error { return nil }, nil)
	for body, status := range map[string]int{`{"id":"x"}`: 200, `{"id":null,"name":"x"}`: 400, `{"id":"x","name":""}`: 400} {
		req := httptest.NewRequest("PATCH", "/api/v1/change", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		api.ServeHTTP(w, req)
		require.Equal(t, status, w.Code, body)
	}
	raw, err := openapi.Generate(api, openapi.Options{Title: "Users", Version: "v1", OperationIDs: []string{"user.change"}})
	require.NoError(t, err)
	var doc struct {
		Paths map[string]map[string]struct {
			RequestBody struct {
				Content map[string]struct {
					Schema struct {
						Required   []string
						Properties map[string]json.RawMessage
					}
				}
			}
		}
	}
	require.NoError(t, json.Unmarshal(raw, &doc))
	schema := doc.Paths["/api/v1/change"]["patch"].RequestBody.Content["application/json"].Schema
	require.Equal(t, []string{"id"}, schema.Required)
	require.JSONEq(t, `{"type":"string"}`, string(schema.Properties["id"]))
}

type fileRequest struct {
	router.Meta `method:"GET" path:"/file"`
}

func TestRejectFilePointer(t *testing.T) {
	err := endpoint.NewGroup("/api").Bind(func(context.Context, *fileRequest) (*respond.File, error) { return nil, nil })
	require.ErrorContains(t, err, "respond.File")
}

func TestInternalErrorsBypassBusinessMapper(t *testing.T) {
	for _, mode := range []string{"interceptor", "file", "business"} {
		t.Run(mode, func(t *testing.T) {
			g := endpoint.NewGroup("/api")
			if mode == "interceptor" {
				g.Intercept(func(endpoint.Handler) endpoint.Handler {
					return func(context.Context, any) (any, error) { return 42, nil }
				})
			}
			mapped := 0
			var events []respond.ErrorEvent
			p := &respond.ErrorPolicy{MapError: func(e error) error {
				mapped++
				return &httperror.Error{Status: 409, Code: 1001, Message: "conflict", Err: e}
			}, OnError: func(_ context.Context, e respond.ErrorEvent) { events = append(events, e) }}
			api := buildAPI(t, g, func(context.Context, *fileRequest) (respond.File, error) {
				if mode == "business" {
					return respond.File{}, errors.New("business error")
				}
				return respond.File{Body: io.NopCloser(strings.NewReader("content"))}, nil
			}, p)
			w := httptest.NewRecorder()
			api.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/file", nil))
			require.Len(t, events, 1)
			if mode == "business" {
				require.Equal(t, 1, mapped)
				require.Equal(t, 409, w.Code)
				return
			}
			require.Zero(t, mapped)
			require.Equal(t, 500, w.Code)
			require.NotEqual(t, "handler", events[0].Phase)
		})
	}
}

type failedReader struct{}

func (failedReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestTruncatedDownload(t *testing.T) {
	for _, content := range []string{"partial", strings.Repeat("x", 128<<10)} {
		api := buildAPI(t, endpoint.NewGroup("/api"), func(context.Context, *fileRequest) (respond.File, error) {
			return respond.File{Name: "data.csv", Body: io.NopCloser(io.MultiReader(strings.NewReader(content), failedReader{}))}, nil
		}, nil)
		s := httptest.NewServer(api)
		resp, err := s.Client().Get(s.URL + "/api/v1/file")
		if err == nil {
			_, err = io.ReadAll(resp.Body)
			require.NoError(t, resp.Body.Close())
		}
		s.Close()
		require.Error(t, err, "truncated download completed normally")
	}
}

func TestStatusDiagnostic(t *testing.T) {
	type created struct {
		router.Meta `method:"POST" path:"/new" status:"201"`
	}
	err := endpoint.NewGroup("/").Bind(func(context.Context, *created) error { return nil })
	require.ErrorContains(t, err, "201")
}

func TestIndependentModuleGroups(t *testing.T) {
	type users struct {
		router.Meta `method:"GET" path:"/users"`
	}
	type orders struct {
		router.Meta `method:"GET" path:"/orders"`
	}
	var groups []router.Group
	for name, h := range map[string]any{"users": func(context.Context, *users) error { return nil }, "orders": func(context.Context, *orders) error { return nil }} {
		g := endpoint.NewGroup("/api")
		require.NoError(t, g.Bind(h))
		_, err := g.BuildNamed("bad name")
		require.Error(t, err)
		group, err := g.BuildNamed(name)
		require.NoError(t, err)
		groups = append(groups, group)
	}
	api, err := router.NewDeclared(nil, router.DeclaredOptions{Groups: groups})
	require.NoError(t, err)
	for _, path := range []string{"/api/v1/users", "/api/v1/orders"} {
		w := httptest.NewRecorder()
		api.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		require.Equal(t, 200, w.Code)
	}
}

func TestUnknownFieldPolicy(t *testing.T) {
	type item struct {
		Count int `json:"count" input:"accept=string" v:"present"`
	}
	type save struct {
		router.Meta `method:"POST" path:"/save" operationId:"item.save"`
		Items       []item `json:"items" v:"present,min=1"`
	}
	for _, strict := range []bool{false, true} {
		g := endpoint.NewGroup("/api").Binding(binding.Options{Limits: request.Options{RejectUnknown: strict}})
		calls := 0
		api := buildAPI(t, g, func(_ context.Context, in *save) (int, error) {
			calls++
			return in.Items[0].Count, nil
		}, nil)
		for _, tc := range []struct {
			body           string
			normal, strict int
		}{
			{`{"items":[{"count":"3"}]}`, 200, 200},
			{`{"items":[{"count":"3"}],"admin":{"id":42}}`, 200, 400},
			{`{"items":[{"count":"3","clientOnly":true}]}`, 200, 400},
			{`{"items":[{"count":"bad","extra":0}]}`, 400, 400},
			{`{"items":[{"unknown":"3"}]}`, 400, 400},
			{`{"items":[{"count":"3"}],"extra":1,"extra":2}`, 400, 400},
			{`{"items":[{"count":"3"}],"extra":}`, 400, 400},
		} {
			want := tc.normal
			if strict {
				want = tc.strict
			}
			r := httptest.NewRequest("POST", "/api/v1/save", strings.NewReader(tc.body))
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			api.ServeHTTP(w, r)
			require.Equal(t, want, w.Code, tc.body)
			if want == 200 {
				require.Contains(t, w.Body.String(), `"data":3`)
			}
		}
		if strict {
			require.Equal(t, 1, calls)
		} else {
			require.Equal(t, 3, calls)
		}
		spec, err := openapi.Generate(api, openapi.Options{Title: "test", Version: "1", OperationIDs: []string{"item.save"}})
		require.NoError(t, err)
		flag := `"additionalProperties":true`
		if strict {
			flag = `"additionalProperties":false`
		}
		require.Equal(t, 2, strings.Count(string(spec), flag))
	}
}

type strictInput struct {
	router.Meta `method:"POST" path:"/save"`
	Count       int    `json:"count" v:"present"`
	Note        string `json:"note"`
}

func (s *strictInput) Validate(c *validation.Context) {
	if c.Valid("Count") && s.Count == 7 {
		c.Add("Count", "validation", "保留编号")
	}
}

func TestRouteStrictnessPreservesConfiguration(t *testing.T) {
	opts := request.Options{MaxBytes: 48, IgnoreUnknown: true}.WithInput(func(_ request.Source, f reflect.StructField) request.InputRule {
		if f.Name == "Count" {
			return request.InputRule{Input: "accept=string"}
		}
		return request.InputRule{}
	})
	g := endpoint.NewGroup("/api").Binding(binding.Options{Limits: opts, Validation: tags.Options{Messages: map[string]string{"Count.present": "请输入编号"}}})
	save := func(_ context.Context, in *strictInput) (int, error) { return in.Count, nil }
	require.NoError(t, g.Group("/strict").With().RejectUnknown().Bind(save))
	require.NoError(t, g.Group("/default").Bind(save))
	child := g.Group("/child").With().Binding(binding.Options{
		Limits:     request.Options{RejectUnknown: true},
		Validation: tags.Options{Messages: map[string]string{"Count.type": "编号格式错误"}},
	})
	require.NoError(t, child.Bind(save))
	group, err := g.Build()
	require.NoError(t, err)
	api, err := router.NewDeclared(nil, router.DeclaredOptions{Groups: []router.Group{group}})
	require.NoError(t, err)
	for _, tc := range []struct {
		route, body string
		status      int
		want        string
	}{
		{"strict", `{"count":"3"}`, 200, `"data":3`},
		{"child", `{"count":"3"}`, 200, `"data":3`},
		{"child", `{"count":"bad"}`, 400, "编号格式错误"},
		{"child", `{}`, 400, "请输入编号"},
		{"child", `{"count":3,"extra":true}`, 400, "请求包含未知参数"},
		{"child", `{"count":3,"note":"abcdefghijklmnopqrstuvwxyzabcdefghijklmnop"}`, 413, ""},
		{"strict", `{"count":"7"}`, 400, "保留编号"},
		{"strict", `{}`, 400, "请输入编号"},
		{"strict", `{"count":"3","extra":true}`, 400, "请求包含未知参数"},
		{"strict", `{"count":3,"note":"abcdefghijklmnopqrstuvwxyzabcdefghijklmnop"}`, 413, ""},
		{"default", `{"count":"3","extra":true}`, 200, `"data":3`},
	} {
		r := httptest.NewRequest("POST", "/api/"+tc.route+"/v1/save", strings.NewReader(tc.body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		require.Equal(t, tc.status, w.Code, tc)
		require.Contains(t, w.Body.String(), tc.want)
	}
}

func TestQueryContractUnknownPolicy(t *testing.T) {
	type list struct {
		router.Meta `method:"GET" path:"/items" operationId:"items.list"`
		N           int `query:"n"`
	}
	for _, strict := range []bool{false, true} {
		g := endpoint.NewGroup("/api").Binding(binding.Options{Limits: request.Options{RejectUnknown: strict}})
		api := buildAPI(t, g, func(_ context.Context, q *list) (int, error) { return q.N, nil }, nil)
		found := false
		for _, p := range api.Policies() {
			if p.Contract != nil && p.Contract.OperationID == "items.list" {
				found = true
				require.Equal(t, !strict, p.Contract.IgnoreUnknown)
				require.Empty(t, p.Contract.BodySource)
			}
		}
		require.True(t, found)
		w := httptest.NewRecorder()
		api.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/items?n=3&extra=1", nil))
		if strict {
			require.Equal(t, 400, w.Code)
		} else {
			require.Equal(t, 200, w.Code)
		}
	}
}
