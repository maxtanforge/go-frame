//go:build !race

package tags_test

import (
	"reflect"
	"testing"

	"github.com/maxtanforge/go-frame/validation"
	"github.com/maxtanforge/go-frame/validation/tags"
	"github.com/stretchr/testify/require"
)

func TestFieldOnlyAllocationBudget(t *testing.T) {
	type input struct {
		Name string `v:"required"`
		Code string `v:"required"`
	}
	p, err := tags.Prepare(reflect.TypeFor[input]())
	require.NoError(t, err)
	dto := &input{Name: "Ada", Code: "A"}
	states := map[string]validation.FieldState{
		"Name": {Path: validation.Path{"name"}, Present: true, Decoded: true},
		"Code": {Path: validation.Path{"code"}, Present: true, Decoded: true},
	}
	allocs := testing.AllocsPerRun(100, func() {
		if err := p.Validate(dto, states); err != nil {
			t.Fatal(err)
		}
	})
	t.Logf("field-only validation: %.0f allocations", allocs)
	require.LessOrEqual(t, allocs, 16.0)
}
