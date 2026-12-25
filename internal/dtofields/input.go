package dtofields

import (
	"strings"

	"github.com/maxtanforge/go-frame/internal/timeinput"
)

// Input holds the source-independent meaning of an input tag. The decoder
// checks the field type and source separately. No callbacks or defaults belong here.
type Input struct {
	Trim                        bool
	Empty, Null, Accept, Layout string
}

// ParseInput accepts an empty policy for fields without an input declaration.
func ParseInput(raw string) (Input, bool) {
	var in Input
	if raw == "" {
		return in, true
	}
	for option := range strings.SplitSeq(raw, ",") {
		key, value, hasValue := strings.Cut(option, "=")
		switch key {
		case "trim":
			if in.Trim || hasValue {
				return Input{}, false
			}
			in.Trim = true
		case "empty", "null":
			if value != "omit" && value != "reject" {
				return Input{}, false
			}
			mode := &in.Empty
			if key == "null" {
				mode = &in.Null
			}
			if *mode != "" {
				return Input{}, false
			}
			*mode = value
		case "accept":
			if in.Accept != "" {
				return Input{}, false
			}
			switch value {
			case "string", "integer", "number", "json", "millis":
				in.Accept = value
			default:
				return Input{}, false
			}
		case "time":
			layout, ok := timeinput.Layout(value)
			if !ok || in.Layout != "" {
				return Input{}, false
			}
			in.Layout = layout
		default:
			return Input{}, false
		}
	}
	return in, true
}

// EmptyMode describes what happens to a blank input. If omission is followed
// by a presence check, the effective wire constraint is rejection.
func (in Input) EmptyMode(required bool) string {
	if required && in.Empty == "omit" {
		return "reject"
	}
	return in.Empty
}
