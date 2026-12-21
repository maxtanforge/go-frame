//go:build !race

package endpoint_test

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestQueryHandlerAllocationBudget(t *testing.T) {
	// Baseline: Binding 48, Meta 49. Allow runtime variation, but catch
	// restoring the extra validation pass (63 and 64 allocations).
	const limit = 56
	for _, tc := range queryHandlers(t) {
		t.Run(tc.name, func(t *testing.T) {
			allocs := testing.AllocsPerRun(100, func() { tc.serve(t) })
			t.Logf("%.0f allocations per query", allocs)
			require.LessOrEqual(t, allocs, float64(limit))
		})
	}
}
