package main

import (
	"testing"

	"github.com/maxtanforge/go-frame/examples/database/ent/ent"
	"github.com/maxtanforge/go-frame/pagination"
	"github.com/stretchr/testify/require"
)

func TestPublicPage(t *testing.T) {
	page := pagination.Page[*ent.Product]{Current: 1, Size: 20, Total: 1, Pages: 1, Records: []*ent.Product{{Name: "demo"}}}
	window, err := pagination.NewWindow(1, 20, pagination.DefaultLimits())
	require.NoError(t, err)
	require.NoError(t, page.Validate(window))
	result, err := pagination.Map(page, func(p *ent.Product) (string, error) { return p.Name, nil })
	require.NoError(t, err)
	require.Equal(t, []string{"demo"}, result.Records)
}
