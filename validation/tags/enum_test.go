package tags_test

import (
	"reflect"
	"testing"

	"github.com/maxtanforge/go-frame/validation"
	"github.com/maxtanforge/go-frame/validation/tags"
	"github.com/stretchr/testify/require"
)

type region string

func (region) EnumValues() []region { return []region{"north east", "a,b|c"} }

type duplicate uint8

func (duplicate) EnumValues() []duplicate { return []duplicate{1, 1} }

type mismatch int

func (mismatch) EnumValues() []int { return []int{1} }

func TestTypedEnumDeclarations(t *testing.T) {
	for _, dto := range []any{
		struct {
			X region `v:"enum,oneof=a b"`
		}{},
		struct {
			X region `v:"oneof=a b,enum"`
		}{},
		struct {
			X region `v:"enum,enum"`
		}{},
		struct {
			X int `v:"enum"`
		}{},
		struct {
			X duplicate `v:"enum"`
		}{},
		struct {
			X mismatch `v:"enum"`
		}{},
		struct {
			X region `v:"enum=bad"`
		}{},
		struct {
			X region `v:"enum" d:"outside"`
		}{},
	} {
		_, err := tags.Prepare(reflect.TypeOf(dto))
		require.ErrorIs(t, err, validation.ErrSchema)
	}
	type input struct {
		X       *region  `v:"enum" d:"north east"`
		Regions []region `v:"dive,enum"`
	}
	p, err := tags.Prepare(reflect.TypeFor[input]())
	require.NoError(t, err)
	require.NoError(t, p.Validate(input{Regions: []region{"north east", "a,b|c"}}, nil))
	require.ErrorIs(t, p.Validate(input{Regions: []region{"north"}}, nil), validation.ErrInvalid)
}
