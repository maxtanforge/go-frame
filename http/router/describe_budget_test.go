//go:build !race

package router

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
)

// A small public selection should not allocate an index of the private routes.
func TestDescribeSelectionAllocationBudget(t *testing.T) {
	r := &Declared{policies: make([]RoutePolicy, 4096)}
	for i := range r.policies {
		r.policies[i].Contract = &Contract{OperationID: "route." + strconv.Itoa(i)}
	}
	out, err := r.Describe("route.4095", "route.0")
	require.NoError(t, err)
	require.Len(t, out, 2)
	require.Equal(t, "route.4095", out[0].OperationID)
	require.Equal(t, "route.0", out[1].OperationID)

	allocs := func(n int) float64 {
		catalog := &Declared{policies: r.policies[:n]}
		return testing.AllocsPerRun(20, func() {
			items, err := catalog.Describe("route.0")
			if err != nil || len(items) != 1 {
				t.Fatalf("select one of %d: %d results, %v", n, len(items), err)
			}
		})
	}
	small, large := allocs(1), allocs(len(r.policies))
	t.Logf("one selection in 1 vs 4096 routes: %.0f vs %.0f allocations", small, large)
	require.LessOrEqual(t, large, small+1)
}
