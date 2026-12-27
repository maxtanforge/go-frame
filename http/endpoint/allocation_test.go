//go:build !race

package endpoint_test

import (
	"reflect"
	"testing"

	"github.com/maxtanforge/go-frame/optional"
	"github.com/maxtanforge/go-frame/validation/tags"
	"github.com/stretchr/testify/require"
)

func TestQueryHandlerAllocationBudget(t *testing.T) {
	// Allow for runtime differences while guarding the single-pass path.
	const limit = 49
	for _, tc := range queryHandlers(t) {
		t.Run(tc.name, func(t *testing.T) {
			allocs := testing.AllocsPerRun(100, func() { tc.serve(t) })
			t.Logf("%.0f allocations per query", allocs)
			require.LessOrEqual(t, allocs, float64(limit))
		})
	}
}

func TestDTOValidationAllocationBudget(t *testing.T) {
	rules, err := tags.Prepare(reflect.TypeFor[validationItem]())
	require.NoError(t, err)
	in := validationItem{Name: "test", Rank: optional.Field[int]{Present: true, Value: 1}}
	allocs := testing.AllocsPerRun(100, func() {
		if err := rules.Validate(&in, nil); err != nil {
			t.Fatal(err)
		}
	})
	t.Logf("%.0f allocations per validation", allocs)
	require.LessOrEqual(t, allocs, float64(10))
}
