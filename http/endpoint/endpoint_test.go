package endpoint_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/maxtanforge/go-frame/http/binding"
	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/middleware"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/optional"
	operationhttp "github.com/maxtanforge/go-frame/telemetry/operation/http"
	"github.com/stretchr/testify/require"
)

type create struct {
	router.Meta `method:"POST" path:"/create" operationId:"item.create" summary:"新增" tags:"items"`
	Number      int `json:"number" input:"accept=string" v:"gte=1"`
}
type update struct {
	router.Meta `method:"PATCH" path:"/{id}" operationId:"item.update" status:"204"`
	ID          string `path:"id" v:"required"`
	Body        struct {
		Sort optional.Field[int] `json:"sort" input:"accept=string" v:"gte=0"`
	}
}
type list struct {
	router.Meta `method:"GET" path:"/list" version:"v2"`
	Page        int `query:"page" d:"1" v:"gte=1"`
}
type controller struct{ hits []string }

func (c *controller) Create(_ context.Context, req *create) (int, error) {
	c.hits = append(c.hits, "create")
	return req.Number, nil
}
func (c *controller) Update(_ context.Context, req *update) error {
	if req.ID != "12" || !req.Body.Sort.Present || req.Body.Sort.Value != 0 {
		return errors.New("wrong input")
	}
	return nil
}
func (c *controller) List(_ context.Context, req *list) ([]int, error) { return []int{req.Page}, nil }
func (c *controller) Ignore()                                          {}

type pendingDeadline struct {
	context.Context
	at time.Time
}

func (c pendingDeadline) Deadline() (time.Time, bool) { return c.at, true }

func TestNoContentDeadlineBeforeTimerCallback(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := endpoint.NewGroup("/items").Intercept(func(next endpoint.Handler) endpoint.Handler {
			return func(ctx context.Context, in any) (any, error) {
				out, err := next(ctx, in)
				time.Sleep(2 * time.Second)
				return out, err
			}
		})
		require.NoError(t, g.Bind(new(controller)))
		group, err := g.Build()
		require.NoError(t, err)
		var event middleware.RequestEvent
		r, err := router.NewDeclared(nil, router.DeclaredOptions{
			Groups: []router.Group{group},
			Router: router.Options{OnRequest: func(_ context.Context, e middleware.RequestEvent) { event = e }},
		})
		require.NoError(t, err)
		ctx := pendingDeadline{Context: context.Background(), at: time.Now().Add(time.Second)}
		req := httptest.NewRequestWithContext(ctx, http.MethodPatch, "/items/v1/12", strings.NewReader(`{"sort":0}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Trace-ID", "deadline-test")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		require.True(t, event.TimedOut)
		require.Equal(t, http.StatusGatewayTimeout, rec.Code)
		require.Equal(t, rec.Code, event.Status)
	})
}

func TestTree(t *testing.T) {
	c := new(controller)
	wrap := func(name string) func(http.Handler) http.Handler {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				c.hits = append(c.hits, name)
				next.ServeHTTP(w, r)
				c.hits = append(c.hits, "-"+name)
			})
		}
	}
	g := endpoint.NewGroup("/api").Use(wrap("root"))
	sub := g.Group("/items").Use(wrap("group")).Name("商品").Intercept(func(next endpoint.Handler) endpoint.Handler {
		return func(ctx context.Context, in any) (any, error) {
			c.hits = append(c.hits, "in")
			v, e := next(ctx, in)
			c.hits = append(c.hits, "out")
			return v, e
		}
	})
	require.NoError(t, sub.Bind(c))
	group, e := g.Build()
	require.NoError(t, e)
	r, e := router.NewDeclared(nil, router.DeclaredOptions{Groups: []router.Group{group}})
	require.NoError(t, e)
	call := func(method, path, body string, status int) string {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, "/api/items/"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		require.Equal(t, status, w.Code, w.Body.String())
		return w.Body.String()
	}
	require.Contains(t, call("POST", "v1/create", `{"number":"3"}`, 200), `"data":3`)
	require.Equal(t, []string{"root", "group", "in", "create", "out", "-group", "-root"}, c.hits)
	c.hits = nil
	call("POST", "v1/create", `{"number":0}`, 400)
	require.Equal(t, []string{"root", "group", "-group", "-root"}, c.hits)
	require.Empty(t, call("PATCH", "v1/12", `{"sort":"0"}`, 204))
	call("PATCH", "v1/12", `{"sort":-1}`, 400)
	call("PATCH", "v1/12", `{"id":"bad","sort":0}`, 204)
	require.Contains(t, call("GET", "v2/list", "", 200), `"data":[1]`)
	for _, p := range r.Policies() {
		if p.Contract != nil && p.Contract.OperationID == "item.create" {
			require.Equal(t, "item.create", p.Operation.Action)
			require.Equal(t, "商品", p.Contract.Module)
			require.Equal(t, "number", p.Contract.Parameters[0].Name)
			return
		}
	}
	t.Fatal("missing contract")
}

type download struct {
	router.Meta `method:"GET" path:"/download"`
}
type body struct {
	io.Reader
	closed int
}

func (b *body) Close() error { b.closed++; return nil }
func TestDownload(t *testing.T) {
	b := &body{Reader: strings.NewReader("sample")}
	g := endpoint.NewGroup("/").WithoutVersion()
	require.NoError(t, g.Bind(func(context.Context, *download) (respond.File, error) {
		return respond.File{Name: "你好.txt", Body: b}, nil
	}))
	v, e := g.Build()
	require.NoError(t, e)
	w := httptest.NewRecorder()
	v.Routes[0].Handler.ServeHTTP(w, httptest.NewRequest("GET", "/download", nil))
	require.Equal(t, "sample", w.Body.String())
	require.Equal(t, 1, b.closed)
	require.Contains(t, w.Header().Get("Content-Disposition"), "attachment")
}
func TestInvalidGroups(t *testing.T) {
	g := endpoint.NewGroup("/api")
	require.Error(t, g.Binding(binding.Options{MapError: func(e error) error { return e }}).Bind(new(controller)))
	g = endpoint.NewGroup("/api")
	require.Error(t, g.Use(nil).Bind(new(controller)))
	g = endpoint.NewGroup("/api")
	require.NoError(t, g.Bind(new(controller)))
	require.NoError(t, g.Bind(new(controller)))
	_, err := g.Build()
	require.Error(t, err)
	g = endpoint.NewGroup("/api")
	require.Error(t, g.Public().Bind(new(controller)))
}

func TestSingleInvocation(t *testing.T) {
	calls := 0
	g := endpoint.NewGroup("/").Intercept(func(next endpoint.Handler) endpoint.Handler {
		return func(ctx context.Context, in any) (any, error) {
			if _, err := next(ctx, in); err != nil {
				return nil, err
			}
			return next(ctx, in)
		}
	})
	require.NoError(t, g.Bind(func(context.Context, *download) (string, error) { calls++; return "ok", nil }))
	routes, err := g.Build()
	require.NoError(t, err)
	w := httptest.NewRecorder()
	routes.Routes[0].Handler.ServeHTTP(w, httptest.NewRequest("GET", "/v1/download", nil))
	require.Equal(t, 1, calls)
	require.Equal(t, 500, w.Code)
}

func TestMetadataOverride(t *testing.T) {
	g := endpoint.NewGroup("/api")
	sub := g.With().Operation(operationhttp.Metadata{Action: "legacy.create"})
	require.NoError(t, sub.Bind(new(controller).Create))
	group, err := g.Build()
	require.NoError(t, err)
	r := group.Routes[0]
	require.Equal(t, "legacy.create", r.Operation.Action)
	require.Equal(t, "item.create", r.Contract.OperationID)
	require.True(t, r.Contract.Envelope)
	require.Equal(t, "int", r.Contract.ResponseType.String())
	require.Equal(t, "number", r.Contract.Parameters[0].Label)
}

func TestSingleMethodScopeCannotBeReused(t *testing.T) {
	for _, nested := range []bool{false, true} {
		root := endpoint.NewGroup("/api")
		h := new(controller)
		public := root.Public()
		second := public
		if nested {
			second = public.With()
		}
		require.NoError(t, public.Bind(h.Create))
		require.Error(t, second.BindMethods(h.List))
		_, err := root.Build()
		require.Error(t, err)
	}
}
