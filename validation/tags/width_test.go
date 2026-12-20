package tags_test

import (
	"reflect"
	"testing"

	"github.com/maxtanforge/go-frame/validation/tags"
	"github.com/stretchr/testify/require"
)

func TestChoiceFitsDestination(t *testing.T) {
	type dto struct {
		Small int8 `v:"oneof=1 300"`
	}
	_, err := tags.Prepare(reflect.TypeFor[dto]())
	require.Error(t, err)
}
