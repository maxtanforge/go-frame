package endpoint

import (
	"context"
	"errors"

	"github.com/maxtanforge/go-frame/pagination"
)

// Page uses a previously bound pagination input, calls query once and maps
// the resulting records in order. A page inconsistent with the bound window
// fails before projection. Access control and filtering stay in query.
func Page[F, A, B any](ctx context.Context, input pagination.Input, filter F, query func(context.Context, F, pagination.Window) (pagination.Page[A], error), project func(A) (B, error)) (*pagination.Page[B], error) {
	if ctx == nil || query == nil {
		return nil, errors.New("endpoint: page requires context and query")
	}
	if project == nil {
		return nil, pagination.ErrNilMapper
	}
	w, err := input.Window()
	if err != nil {
		return nil, err
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	page, err := query(ctx, filter, w)
	if err != nil {
		return nil, err
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	if err = page.Validate(w); err != nil {
		return nil, err
	}
	out, err := pagination.Map(page, func(row A) (B, error) {
		if err := ctx.Err(); err != nil {
			var zero B
			return zero, err
		}
		return project(row)
	})
	if err != nil {
		return nil, err
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	return &out, nil
}

// PageValues is Page for an infallible record constructor.
func PageValues[F, A, B any](ctx context.Context, input pagination.Input, filter F, query func(context.Context, F, pagination.Window) (pagination.Page[A], error), project func(A) B) (*pagination.Page[B], error) {
	if project == nil {
		return nil, pagination.ErrNilMapper
	}
	return Page(ctx, input, filter, query, func(row A) (B, error) { return project(row), nil })
}
