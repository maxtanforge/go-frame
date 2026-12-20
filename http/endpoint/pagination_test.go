package endpoint_test

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/maxtanforge/go-frame/http/binding"
	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/pagination"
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
