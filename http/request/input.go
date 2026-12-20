package request

import (
	"encoding/json"
	"reflect"
	"regexp"
	"strings"
	"time"

	"github.com/maxtanforge/go-frame/id"
)

// RouteMeta is the non-bindable endpoint marker exposed as router.Meta.
type RouteMeta struct{}

type inputPolicy struct {
	trim                        bool
	empty, null, accept, layout string
	location                    *time.Location
}

var decimalText = regexp.MustCompile("^-?[0-9]+(?:[.][0-9]+)?(?:[eE][+-]?[0-9]+)?$")

func (f *Field) compileInput(sf reflect.StructField, o Options) error {
	raw, ok := sf.Tag.Lookup("input")
	f.Input = raw
	if !ok {
		return nil
	}
	invalid := func() error { return schemaError(sf.Name + ": invalid or conflicting input policy") }
	t := inputType(sf.Type)
	if o.Source == Path || !scalarType(t) || f.stringJSON || t == reflect.TypeFor[id.ID]() {
		return invalid()
	}
	seen := map[string]bool{}
	p := &f.policy
	for _, option := range strings.Split(raw, ",") {
		key, value, eq := strings.Cut(option, "=")
		if seen[key] || key == "" {
			return invalid()
		}
		seen[key] = true
		switch key {
		case "trim":
			if eq {
				return invalid()
			}
			p.trim = true
		case "empty":
			if value != "omit" && value != "reject" {
				return invalid()
			}
			p.empty = value
		case "null":
			if o.Source != JSON || f.Nullable || (value != "omit" && value != "reject") {
				return invalid()
			}
			p.null = value
		case "accept":
			if o.Source != JSON {
				return invalid()
			}
			switch value {
			case "millis":
				if t != preparedTime {
					return invalid()
				}
			case "integer", "number":
				if t.Kind() != reflect.String {
					return invalid()
				}
			case "string":
				if t.Kind() < reflect.Int || t.Kind() > reflect.Float64 || t.Kind() == reflect.Uintptr {
					return invalid()
				}
			default:
				return invalid()
			}
			p.accept = value
		case "time":
			if t != preparedTime {
				return invalid()
			}
			switch value {
			case "date":
				p.layout = time.DateOnly
			case "datetime":
				p.layout = time.DateTime
			case "rfc3339":
				p.layout = time.RFC3339
			default:
				return invalid()
			}
			p.location = o.Location
			if p.location == nil {
				p.location = time.UTC
			}
		default:
			return invalid()
		}
	}
	if p.accept == "millis" && p.layout == "" {
		return invalid()
	}
	return nil
}

// normalize runs only after structural limits and duplicate keys have been checked.
func (p inputPolicy) normalize(raw any) (any, bool, bool) {
	if raw == nil {
		return nil, p.null == "omit", p.null != "reject"
	}
	var s string
	switch v := raw.(type) {
	case []string:
		if len(v) != 1 {
			return raw, false, true
		}
		s = v[0]
	case string:
		s = v
	case json.Number:
		if p.accept == "number" || p.accept == "integer" && !strings.ContainsAny(string(v), ".eE") {
			return string(v), false, true
		}
		return raw, false, true
	default:
		return raw, false, true
	}
	if p.trim {
		s = strings.TrimSpace(s)
	}
	if s == "" && p.empty != "" {
		return raw, p.empty == "omit", p.empty != "reject"
	}
	if _, ok := raw.([]string); ok {
		return []string{s}, false, true
	}
	return s, false, true
}

func (f Field) setText(v reflect.Value, s string) bool {
	if f.policy.layout == "" {
		return setText(v, s)
	}
	t, err := time.ParseInLocation(f.policy.layout, s, f.policy.location)
	if err != nil {
		return false
	}
	if v.Kind() == reflect.Pointer {
		v.Set(reflect.ValueOf(&t))
	} else {
		v.Set(reflect.ValueOf(t))
	}
	return true
}
