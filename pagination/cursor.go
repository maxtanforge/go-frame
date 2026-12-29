package pagination

import (
	"context"
	"errors"
)

// ErrCursorOrder reports a row that did not strictly advance the supplied key.
var ErrCursorOrder = errors.New("pagination: cursor order did not advance")

// CursorPage carries visible records and an exclusive continuation key.
// Next is absent on the last page. It is not a signed access token.
type CursorPage[T, C any] struct {
	Records []T  `json:"records"`
	HasMore bool `json:"has_more"`
	Next    *C   `json:"next,omitempty"`
}

// CursorQuery reads rows in a stable unique order, including any tie breaker.
// Compare(a,b) must be negative when a comes before b. Keys should be detached
// immutable values. Fetch must apply the same filters and exclusive ordering
// on every call, returning up to limit rows including the one-row probe.
type CursorQuery[T, C any] struct {
	Size, MaxSize int64
	Key           func(T) C
	Compare       func(a, b C) int
	Fetch         func(ctx context.Context, after *C, limit int64) ([]T, error)
}

// Page reads a single bounded page. A nil after starts the scan.
func (q CursorQuery[T, C]) Page(ctx context.Context, after *C) (CursorPage[T, C], error) {
	var zero CursorPage[T, C]
	window, err := NewWindow(1, q.Size, Limits{MaxSize: q.MaxSize})
	if err != nil || ctx == nil || q.Key == nil || q.Compare == nil || q.Fetch == nil {
		return zero, ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	var prev C
	var start *C
	if after != nil {
		prev = *after
		copyKey := prev
		start = &copyKey
	}
	rows, err := q.Fetch(ctx, start, window.FetchSize())
	if err != nil {
		return zero, err
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if int64(len(rows)) > window.FetchSize() {
		return zero, ErrInvalid
	}
	var next *C
	for i, row := range rows {
		key := q.Key(row)
		if (i > 0 || after != nil) && q.Compare(prev, key) >= 0 {
			return zero, ErrCursorOrder
		}
		if int64(i) == q.Size {
			last := prev
			next = &last
			rows = rows[:i]
			break
		}
		prev = key
	}
	return CursorPage[T, C]{Records: append([]T{}, rows...), HasMore: next != nil, Next: next}, nil
}

// Walk consumes bounded batches synchronously. It stops on the first error or
// cancellation and never fetches another page after a failed callback.
func (q CursorQuery[T, C]) Walk(ctx context.Context, after *C, visit func(context.Context, []T) error) error {
	_, err := q.walk(ctx, after, 0, visit)
	return err
}

// WalkResult describes the records delivered by a successful bounded walk.
// Truncated requires evidence of at least one additional record.
type WalkResult struct {
	Count     int64 `json:"count"`
	Truncated bool  `json:"truncated"`
}

// WalkLimit visits at most limit rows, reducing the final fetch to the
// remaining capacity plus one probe. Errors cannot undo previous visits.
func (q CursorQuery[T, C]) WalkLimit(ctx context.Context, after *C, limit int64, visit func(context.Context, []T) error) (WalkResult, error) {
	if limit <= 0 {
		return WalkResult{}, ErrInvalid
	}
	return q.walk(ctx, after, limit, visit)
}

func (q CursorQuery[T, C]) walk(ctx context.Context, after *C, limit int64, visit func(context.Context, []T) error) (WalkResult, error) {
	if visit == nil || q.Size > q.MaxSize {
		return WalkResult{}, ErrInvalid
	}
	var count int64
	for {
		if limit > 0 {
			q.Size = min(q.Size, limit-count)
		}
		page, err := q.Page(ctx, after)
		if err != nil {
			return WalkResult{}, err
		}
		if err = ctx.Err(); err != nil {
			return WalkResult{}, err
		}
		if len(page.Records) > 0 {
			if err = visit(ctx, page.Records); err != nil {
				return WalkResult{}, err
			}
			count += int64(len(page.Records))
		}
		if err = ctx.Err(); err != nil {
			return WalkResult{}, err
		}
		if !page.HasMore || limit > 0 && count == limit {
			return WalkResult{Count: count, Truncated: page.HasMore}, nil
		}
		after = page.Next
	}
}
