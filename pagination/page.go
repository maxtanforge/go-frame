package pagination

import "errors"

// Page is the counted page result. Total and Pages are
// always numbers. NewPage ensures empty Records serializes as an array.
type Page[T any] struct {
	Current int64 `json:"current"`
	Size    int64 `json:"size"`
	Total   int64 `json:"total"`
	Pages   int64 `json:"pages"`
	Records []T   `json:"records"`
}

// NewPage accepts at most size rows and a nonnegative, explicitly queried total.
// A separately queried total need not share the list's database snapshot.
// It copies the slice; objects inside each record remain caller-owned.
func NewPage[T any](rows []T, w Window, total int64) (Page[T], error) {
	pages, err := pageCount(w, total, len(rows))
	if err != nil {
		return Page[T]{}, err
	}
	records := make([]T, len(rows))
	copy(records, rows)
	return Page[T]{Current: w.Current(), Size: w.Size(), Total: total, Pages: pages, Records: records}, nil
}

// Validate checks that the returned metadata and row count respect the
// requested window. Count and records may come from different snapshots.
func (p Page[T]) Validate(w Window) error {
	pages, err := pageCount(w, p.Total, len(p.Records))
	if err != nil || p.Current != w.Current() || p.Size != w.Size() || p.Pages != pages {
		return ErrInvalid
	}
	return nil
}

func pageCount(w Window, total int64, rows int) (int64, error) {
	if w.Validate() != nil || total < 0 || int64(rows) > w.Size() {
		return 0, ErrInvalid
	}
	pages := total / w.Size()
	if total%w.Size() != 0 {
		pages++
	}
	return pages, nil
}

// ErrNilMapper indicates an application configuration error.
var ErrNilMapper = errors.New("pagination: nil mapper")

// Map transforms each record in order without changing the counting snapshot.
// It never exposes partially transformed records when conversion fails.
func Map[A, B any](page Page[A], convert func(A) (B, error)) (Page[B], error) {
	rows, err := mapRecords(page.Records, convert)
	if err != nil {
		return Page[B]{}, err
	}
	return Page[B]{Current: page.Current, Size: page.Size, Total: page.Total, Pages: page.Pages, Records: rows}, nil
}

// MapValues is Map for a converter that always returns a value.
// A nil converter still returns ErrNilMapper, even for an empty page.
func MapValues[A, B any](page Page[A], convert func(A) B) (Page[B], error) {
	return Map(page, valueMapper(convert))
}

func valueMapper[A, B any](convert func(A) B) func(A) (B, error) {
	if convert == nil {
		return nil
	}
	return func(v A) (B, error) { return convert(v), nil }
}

func mapRecords[A, B any](records []A, convert func(A) (B, error)) ([]B, error) {
	if convert == nil {
		return nil, ErrNilMapper
	}
	rows := make([]B, len(records))
	for i, v := range records {
		value, err := convert(v)
		if err != nil {
			return nil, err
		}
		rows[i] = value
	}
	return rows, nil
}
