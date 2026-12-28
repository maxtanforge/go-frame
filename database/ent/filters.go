package entdb

import (
	"errors"
	"strings"
	"time"
)

// Keyword combines typed Ent predicates with the entity's Or function.
// Empty or whitespace-only searches add no predicate.
func Keyword[P any](text string, or func(...P) P, fields ...func(string) P) ([]P, error) {
	if or == nil || len(fields) == 0 {
		return nil, errors.New("entdb: keyword requires Or and fields")
	}
	text = strings.TrimSpace(text)
	predicates := make([]P, 0, len(fields))
	for _, field := range fields {
		if field == nil {
			return nil, errors.New("entdb: nil keyword field")
		}
		if text != "" {
			predicates = append(predicates, field(text))
		}
	}
	if len(predicates) < 2 {
		return predicates, nil
	}
	return []P{or(predicates...)}, nil
}

// ErrTimeRange signals an empty or inverted half-open interval.
var ErrTimeRange = errors.New("entdb: invalid time range")

// TimeRange builds [start, end) with typed GTE/LT predicates. Nil bounds are open.
func TimeRange[P any](start, end *time.Time, gte, lt func(time.Time) P) ([]P, error) {
	if gte == nil || lt == nil {
		return nil, errors.New("entdb: missing time predicate")
	}
	if start != nil && end != nil && !start.Before(*end) {
		return nil, ErrTimeRange
	}
	result := make([]P, 0, 2)
	if start != nil {
		result = append(result, gte(*start))
	}
	if end != nil {
		result = append(result, lt(*end))
	}
	return result, nil
}
