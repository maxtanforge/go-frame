// Package timeinput shares DTO time formats between decoding and default checks.
package timeinput

import (
	"strconv"
	"time"
)

// Layout resolves the value of a time= option.
func Layout(name string) (string, bool) {
	switch name {
	case "date":
		return time.DateOnly, true
	case "datetime":
		return time.DateTime, true
	case "rfc3339":
		return time.RFC3339, true
	default:
		return "", false
	}
}

// Parse uses Unix milliseconds when no textual format was declared.
func Parse(text, layout string, loc *time.Location) (time.Time, bool) {
	if layout != "" {
		if loc == nil {
			loc = time.UTC
		}
		t, err := time.ParseInLocation(layout, text, loc)
		return t, err == nil
	}
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return time.Time{}, false
	}
	t := time.UnixMilli(n).UTC()
	return t, t.Year() >= 1 && t.Year() <= 9999
}
