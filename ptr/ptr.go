// Package ptr reads optional Go pointers. It does not track request presence.
package ptr

// Value returns the pointed-to value, or its zero value for nil.
func Value[T any](p *T) T {
	var zero T
	return ValueOr(p, zero)
}

// ValueOr keeps supplied zero values and uses fallback only for nil.
func ValueOr[T any](p *T, fallback T) T {
	if p == nil {
		return fallback
	}
	return *p
}

// Map applies fn once and returns a pointer to the result. A nil source or
// absent function produces nil. The value is passed by shallow copy.
func Map[T, U any](p *T, fn func(T) U) *U {
	if p == nil || fn == nil {
		return nil
	}
	return new(fn(*p))
}
