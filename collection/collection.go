// Package collection groups and indexes small in-memory query results.
package collection

import (
	"errors"
	"fmt"
)

// Key accepts stable scalar business keys, including named ID types.
// It excludes floating-point NaNs and dynamically unhashable interfaces.
type Key interface {
	~string | ~bool | ~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64
}

var (
	// ErrDuplicateKey marks a repeated key in a supposedly unique result.
	ErrDuplicateKey = errors.New("collection: duplicate key")
	// ErrNilSelector indicates a missing indexing function.
	ErrNilSelector = errors.New("collection: missing selector")
)

// Map transforms each item once in input order. A missing function returns nil.
// With a function, even an empty input produces an allocated empty slice.
func Map[T, U any](rows []T, fn func(T) U) []U {
	if fn == nil {
		return nil
	}
	out := make([]U, len(rows))
	for i, row := range rows {
		out[i] = fn(row)
	}
	return out
}

// Distinct returns the first occurrence of each key in input order.
func Distinct[K Key](keys []K) []K {
	out := make([]K, 0, len(keys))
	seen := make(map[K]struct{}, len(keys))
	for _, key := range keys {
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, key)
	}
	return out
}

// IndexBy rejects duplicate keys without exposing the key or a partial result.
func IndexBy[T any, K Key](rows []T, key func(T) K) (map[K]T, error) {
	if key == nil {
		return nil, ErrNilSelector
	}
	out := make(map[K]T, len(rows))
	for i, row := range rows {
		k := key(row)
		if _, ok := out[k]; ok {
			return nil, fmt.Errorf("%w at index %d", ErrDuplicateKey, i)
		}
		out[k] = row
	}
	return out, nil
}

// GroupBy preserves row order within each group. It returns nil only when
// the selector is missing. Group iteration order is unspecified.
func GroupBy[T any, K Key](rows []T, key func(T) K) map[K][]T {
	if key == nil {
		return nil
	}
	out := make(map[K][]T)
	for _, row := range rows {
		k := key(row)
		out[k] = append(out[k], row)
	}
	return out
}
