package endpoint_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/pagination"
	"github.com/stretchr/testify/require"
)

type documented struct {
	router.Meta `method:"GET" path:"/all" operationId:"items.list" tags:"products"`
	pagination.Input
	Filter string `query:"filter" d:"internal-default"`
}

func TestPublicDescription(t *testing.T) {
	g := endpoint.NewGroup("/api").Labels(router.Labels{"private": "internal-policy"})
	require.NoError(t, g.Bind(func(context.Context, *documented) (int, error) { return 1, nil }))
	require.NoError(t, g.Bind(new(controller).Create))
	first, err := g.Build()
	require.NoError(t, err)
	first.Routes[0].Contract.Tags[0] = "changed"
	first.Routes[0].Contract.Pagination.MaxSize = 3
	group, err := g.Build()
	require.NoError(t, err)
	r, err := router.NewDeclared(nil, router.DeclaredOptions{Groups: []router.Group{group}})
	require.NoError(t, err)
	empty, err := r.Describe()
	require.NoError(t, err)
	require.Empty(t, empty)
	for _, id := range []string{"items.list", "missing", ""} {
		out, err := r.Describe("items.list", id)
		require.Error(t, err)
		require.Nil(t, out)
	}
	for range 2 {
		out, err := r.Describe("items.list")
		require.NoError(t, err)
		require.Len(t, out, 1)
		require.Equal(t, "public", out[0].Access)
		require.Equal(t, []string{"products"}, out[0].Tags)
		require.Equal(t, pagination.DefaultPolicy(), *out[0].Pagination)
		require.Equal(t, "current", out[0].Parameters[0].Name)
		raw, err := json.Marshal(out)
		require.NoError(t, err)
		for _, private := range []string{"internal-default", "internal-policy", "item.create", "middleware", "execution", "documented", "gte="} {
			require.NotContains(t, string(raw), private)
		}
		out[0].Tags[0] = "changed"
		out[0].Parameters[0].Name = "changed"
		out[0].Pagination.MaxSize = 1
	}
	group.Routes[0].Contract.Summary = "invalid\nsummary"
	_, err = router.NewDeclared(nil, router.DeclaredOptions{Groups: []router.Group{group}})
	require.Error(t, err)
}
