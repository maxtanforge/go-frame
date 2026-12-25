package endpoint_test

import (
	"context"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/maxtanforge/go-frame/http/binding"
	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/request"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/optional"
	"github.com/maxtanforge/go-frame/pagination"
	"github.com/maxtanforge/go-frame/validation"
	"github.com/maxtanforge/go-frame/validation/tags"
	"github.com/stretchr/testify/require"
)

type pageDTO struct {
	router.Meta `method:"GET" path:"/list"`
	pagination.Input
}
type pages struct{}

func (pages) List(_ context.Context, in *pageDTO) ([]int64, error) {
	w, err := in.Window()
	return []int64{w.Current(), w.Size(), w.Offset()}, err
}
func TestPaginationPolicy(t *testing.T) {
	p := pagination.Policy{DefaultSize: 40, Limits: pagination.Limits{MaxSize: 2000, MaxOffset: 2000}}
	g := endpoint.NewGroup("/api")
	require.NoError(t, g.Group("/large").Pagination(p).Binding(binding.Options{}).Bind(&pages{}))
	require.NoError(t, g.Group("/normal").Bind(&pages{}))
	group, err := g.Build()
	require.NoError(t, err)
	r, err := router.NewDeclared(nil, router.DeclaredOptions{Groups: []router.Group{group}})
	require.NoError(t, err)
	for _, tc := range []struct{ group, query, want string }{
		{"large", "", "[1,40,0]"}, {"large", "?current=2&size=2000", "[2,2000,2000]"},
		{"large", "?current=3&size=2000", ""}, {"large", "?size=2001", ""}, {"large", "?current=9223372036854775807", ""},
		{"normal", "", "[1,20,0]"}, {"normal", "?size=100", "[1,100,0]"}, {"normal", "?size=101", ""},
		{"normal", "?size=0", ""}, {"normal", "?current=0", ""}, {"normal", "?size=", ""}, {"normal", "?size=10&size=20", ""},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "/api/"+tc.group+"/v1/list"+tc.query, nil))
		if tc.want == "" {
			require.Equal(t, 400, w.Code, tc.query)
		} else {
			require.Equal(t, 200, w.Code, w.Body.String())
			require.Contains(t, w.Body.String(), tc.want)
		}
	}
	for _, policy := range r.Policies() {
		if policy.Path != "/api/large/v1/list" {
			continue
		}
		require.Equal(t, &p, policy.Contract.Pagination)
		require.Equal(t, "40", policy.Contract.Parameters[1].Default)
		require.Equal(t, "gte=1,lte=2000", policy.Contract.Parameters[1].Rules)
	}
	bad := endpoint.NewGroup("/api").Pagination(pagination.Policy{DefaultSize: 12})
	require.Error(t, bad.Bind(&pages{}))
}

func TestPageMessagesSnapshot(t *testing.T) {
	messages := map[string]string{
		"Input.Current.gte":    "current: min 1",
		"Input.Size.gte":       "size: min 1",
		"Input.Size.lte":       "size: max 100",
		"Input.Current.offset": "offset too large",
		"Input.Size.type":      "size must be numeric",
	}
	g := endpoint.NewGroup("/items").Binding(binding.Options{Validation: tags.Options{Messages: messages}})
	require.NoError(t, g.Bind(&pages{}))
	clear(messages)
	group, err := g.Build()
	require.NoError(t, err)
	api, err := router.NewDeclared(nil, router.DeclaredOptions{Groups: []router.Group{group}})
	require.NoError(t, err)
	for _, tc := range []struct{ query, want string }{
		{"current=0&size=3000", "current: min 1"},
		{"size=0", "size: min 1"},
		{"size=101", "size: max 100"},
		{"current=9223372036854775807", "offset too large"},
		{"size=oops", "size must be numeric"},
	} {
		w := httptest.NewRecorder()
		api.ServeHTTP(w, httptest.NewRequest("GET", "/items/v1/list?"+tc.query, nil))
		require.Equal(t, 400, w.Code)
		require.Contains(t, w.Body.String(), tc.want)
	}
}

func TestPathBindingMessages(t *testing.T) {
	type mixed struct {
		router.Meta `method:"GET" path:"/{id}"`
		ID          int `path:"id"`
		N           int `query:"n"`
	}
	type single struct {
		router.Meta `method:"DELETE" path:"/{id}"`
		ID          int `path:"id"`
	}
	g := endpoint.NewGroup("/items").Binding(binding.Options{Validation: tags.Options{Messages: map[string]string{"ID.type": "invalid item id"}}})
	require.NoError(t, g.Bind(func(context.Context, *mixed) (string, error) { return "", nil }))
	require.NoError(t, g.Bind(func(context.Context, *single) (string, error) { return "", nil }))
	group, err := g.Build()
	require.NoError(t, err)
	api, err := router.NewDeclared(nil, router.DeclaredOptions{Groups: []router.Group{group}})
	require.NoError(t, err)
	for _, tc := range []struct{ method, path string }{{"GET", "/items/v1/bad?n=1"}, {"GET", "/items/v1/bad?n=x"}, {"DELETE", "/items/v1/bad"}} {
		w := httptest.NewRecorder()
		api.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		require.Equal(t, 400, w.Code, w.Body.String())
		require.Contains(t, w.Body.String(), "invalid item id")
	}
}

func TestBindMethodsRejectsPartialRegistration(t *testing.T) {
	h := pages{}
	var missing func(context.Context, *pageDTO) ([]int64, error)
	for _, methods := range [][]any{nil, {h.List, &h}, {h.List, nil}, {h.List, missing}} {
		g := endpoint.NewGroup("/items")
		require.Error(t, g.BindMethods(methods...))
		_, err := g.Build()
		require.Error(t, err)
	}
	g := endpoint.NewGroup("/items")
	require.Error(t, g.Public().BindMethods(h.List, h.List))
	_, err := g.Build()
	require.Error(t, err)
}

func TestInvalidPresenceSelection(t *testing.T) {
	type Fields struct {
		Name optional.Field[string] `json:"name"`
		Rank int                    `json:"rank"`
	}
	for _, typ := range []reflect.Type{
		reflect.TypeFor[struct {
			Fields `present:"Unknown"`
		}](),
		reflect.TypeFor[struct {
			Fields `present:"Name,Name"`
		}](),
		reflect.TypeFor[struct {
			Fields `present:"Rank"`
		}](),
		reflect.TypeFor[struct {
			F Fields `present:"Name"`
		}](),
	} {
		_, err := request.PrepareType(typ, request.Options{Source: request.JSON}, false)
		require.ErrorIs(t, err, request.ErrSchema)
		_, err = tags.Prepare(typ)
		require.ErrorIs(t, err, validation.ErrSchema)
	}
}
