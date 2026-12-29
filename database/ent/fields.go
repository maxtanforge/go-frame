package entdb

import (
	"errors"
	"slices"

	"github.com/maxtanforge/go-frame/internal/isnil"
	"github.com/maxtanforge/go-frame/optional"
)

var (
	// ErrFilter signals a missing predicate or predicate constructor.
	ErrFilter = errors.New("entdb: invalid filter")
	// ErrField signals an inconsistent field state or missing update operation.
	ErrField = errors.New("entdb: invalid update field")
)

// Filters collects typed predicates for one query. Its zero value is ready.
// Reuse a Values snapshot for the same filter in list and export queries.
type Filters[P any] struct {
	values  []P
	invalid bool
}

// NewFilters starts a per-query collection with unconditional predicates.
func NewFilters[P any](initial ...P) *Filters[P] {
	f := new(Filters[P])
	f.AddIf(true, initial...)
	return f
}

// AddIf appends predicates in order when enabled. For optional values prefer
// AddValue, which also defers constructing the predicate until a value exists.
func (f *Filters[P]) AddIf(enabled bool, predicates ...P) {
	if f == nil || !enabled || f.invalid {
		return
	}
	for _, p := range predicates {
		if isnil.Check(p) {
			f.invalid = true
			return
		}
		f.values = append(f.values, p)
	}
}

// AddValue constructs a predicate only for a non-nil value, including zero.
func AddValue[T, P any](f *Filters[P], value *T, build func(T) P) {
	if f == nil || f.invalid {
		return
	}
	if build == nil {
		f.invalid = true
		return
	}
	if value != nil {
		f.AddIf(true, build(*value))
	}
}

// Values snapshots the predicates. Invalid declarations never return a
// partial list. Handle the error before constructing or executing a query.
func (f *Filters[P]) Values() ([]P, error) {
	if f == nil || f.invalid {
		return nil, ErrFilter
	}
	return slices.Clone(f.values), nil
}

// ApplyField applies a validated request field to a mutable Ent builder.
// Omission is a no-op. Explicit null requires clearValue, all other values use set.
// The caller owns write permissions, validation, saving and the transaction.
func ApplyField[T, B any](field optional.Field[T], set func(T) *B, clearValue func() *B) error {
	switch {
	case !field.Present && field.Null:
		return ErrField
	case !field.Present:
		return nil
	case field.Null:
		if clearValue == nil {
			return ErrField
		}
		clearValue()
	default:
		if set == nil {
			return ErrField
		}
		set(field.Value)
	}
	return nil
}
