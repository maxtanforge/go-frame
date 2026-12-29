// Package convert projects explicitly selected fields between Go structs.
// It does not interpret transport or database tags, call methods or coerce types.
package convert

import (
	"errors"
	"fmt"
	"reflect"
)

var (
	// ErrSchema means the declared source and destination cannot be mapped.
	ErrSchema = errors.New("convert: invalid field mapping")
	// ErrNilSource means a source pointer needed to reach a field was nil.
	ErrNilSource = errors.New("convert: nil source")
)

// To constructs a new D from a struct or a pointer to a struct. D must be
// a struct. Its exported fields select same-name fields of identical type.
// Use convert:"Name" to select another Go field or convert:"-" to skip one.
// Named fields are shallow copies, including pointers, slices and maps.
func To[D, S any](src S) (D, error) {
	p, err := lookup(reflect.TypeFor[D](), reflect.TypeFor[S]())
	if err != nil {
		var zero D
		return zero, err
	}
	return project[D](p, src)
}

// Prepare checks a type pair before processing any data. The returned
// function may be reused concurrently, for example as a pagination mapper.
func Prepare[D, S any]() (func(S) (D, error), error) {
	p, err := lookup(reflect.TypeFor[D](), reflect.TypeFor[S]())
	if err != nil {
		return nil, err
	}
	return func(src S) (D, error) { return project[D](p, src) }, nil
}

// Slice checks the schema even for empty input. It returns a non-nil slice
// on success, or nil and the first error with its zero-based record index.
func Slice[D, S any](src []S) ([]D, error) {
	p, err := lookup(reflect.TypeFor[D](), reflect.TypeFor[S]())
	if err != nil {
		return nil, err
	}
	out := make([]D, len(src))
	for i := range src {
		if err := p.apply(reflect.ValueOf(&out[i]).Elem(), reflect.ValueOf(&src[i]).Elem()); err != nil {
			return nil, fmt.Errorf("convert: record[%d]: %w", i, err)
		}
	}
	return out, nil
}

func project[D, S any](p plan, src S) (D, error) {
	var out D
	if err := p.apply(reflect.ValueOf(&out).Elem(), reflect.ValueOf(src)); err != nil {
		var zero D
		return zero, err
	}
	return out, nil
}

func (p plan) apply(dst, src reflect.Value) error {
	if src.Kind() == reflect.Pointer {
		if src.IsNil() {
			return ErrNilSource
		}
		src = src.Elem()
	}
	for _, step := range p {
		value, err := src.FieldByIndexErr(step.from)
		if err != nil {
			return fmt.Errorf("%w: field %s", ErrNilSource, step.name)
		}
		target := dst
		for _, i := range step.to {
			if target.Kind() == reflect.Pointer {
				if target.IsNil() {
					target.Set(reflect.New(target.Type().Elem()))
				}
				target = target.Elem()
			}
			target = target.Field(i)
		}
		target.Set(value)
	}
	return nil
}
