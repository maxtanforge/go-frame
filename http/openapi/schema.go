package openapi

import (
	"encoding"
	"encoding/json"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/id"
)

func scalar(kind string) object                { return object{"type": kind} }
func alternative(s object, kind string) object { return object{"anyOf": []object{s, scalar(kind)}} }
func primitive(t reflect.Type) object {
	switch t.Kind() {
	case reflect.Bool:
		return scalar("boolean")
	case reflect.String:
		return scalar("string")
	case reflect.Float32, reflect.Float64:
		return scalar("number")
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return object{"type": "integer", "minimum": 0}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return scalar("integer")
	}
	return object{}
}

func inputSchema(p router.Parameter) (object, object) {
	t := p.WireType
	array := t.Kind() == reflect.Slice
	if array {
		t = t.Elem()
	}
	pointer := t.Kind() == reflect.Pointer
	if pointer {
		t = t.Elem()
	}
	opts := strings.Split(p.Input, ",")
	s := primitive(t)
	var child object
	switch {
	case t == reflect.TypeFor[id.ID]():
		s = scalar("string")
	case t == reflect.TypeFor[time.Time]():
		s = scalar("integer")
		for _, option := range opts {
			switch option {
			case "time=date":
				s = object{"type": "string", "format": "date"}
			case "time=datetime":
				s = scalar("string")
			case "time=rfc3339":
				s = object{"type": "string", "format": "date-time"}
			}
		}
	case t.Kind() == reflect.Struct:
		child = object{"type": "object", "properties": object{}}
		s = child
	}
	if array {
		if pointer && p.Source == "json" {
			s = alternative(s, "null")
		}
		s = object{"type": "array", "items": s}
	}
	if kind := s["type"]; kind == "integer" || kind == "number" {
		for _, rule := range strings.Split(p.Rules, ",") {
			k, v, _ := strings.Cut(rule, "=")
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil {
				continue
			}
			switch k {
			case "gte":
				s["minimum"] = n
			case "lte":
				s["maximum"] = n
			case "gt":
				s["exclusiveMinimum"] = n
			case "lt":
				s["exclusiveMaximum"] = n
			}
		}
	}
	for _, option := range opts {
		switch option {
		case "accept=string":
			s = alternative(s, "string")
		case "accept=integer", "accept=millis":
			s = alternative(s, "integer")
		case "accept=number":
			s = alternative(s, "number")
		}
	}
	if p.Nullable || slices.Contains(opts, "null=omit") && !p.Required() {
		s = alternative(s, "null")
	}
	return s, child
}

// Bound recursive or unusually large response shapes. A custom encoder owns
// its entire wire representation, so unknown encoders stay unconstrained.
func responseSchema(t reflect.Type, depth int, budget *int) object {
	if depth > 16 || *budget <= 0 {
		return object{}
	}
	*budget--
	if t.Kind() == reflect.Pointer {
		return alternative(responseSchema(t.Elem(), depth+1, budget), "null")
	}
	switch t {
	case reflect.TypeFor[id.ID]():
		return scalar("string")
	case reflect.TypeFor[respond.MillisTime]():
		return scalar("integer")
	case reflect.TypeFor[time.Time]():
		return object{"type": "string", "format": "date-time"}
	case reflect.TypeFor[json.Number]():
		return scalar("number")
	}
	for _, iface := range []reflect.Type{reflect.TypeFor[json.Marshaler](), reflect.TypeFor[encoding.TextMarshaler]()} {
		if t.Implements(iface) || reflect.PointerTo(t).Implements(iface) {
			return object{}
		}
	}
	switch t.Kind() {
	case reflect.Slice, reflect.Array:
		if t.Kind() == reflect.Slice && t.Elem().Kind() == reflect.Uint8 {
			return alternative(object{"type": "string", "contentEncoding": "base64"}, "null")
		}
		a := object{"type": "array", "items": responseSchema(t.Elem(), depth+1, budget)}
		if t.Kind() == reflect.Slice {
			return alternative(a, "null")
		}
		return a
	case reflect.Map:
		return alternative(object{"type": "object", "additionalProperties": responseSchema(t.Elem(), depth+1, budget)}, "null")
	case reflect.Struct:
		properties := object{}
		for i := 0; i < t.NumField() && *budget > 0; i++ {
			f := t.Field(i)
			tag := strings.Split(f.Tag.Get("json"), ",")
			if !f.IsExported() || tag[0] == "-" {
				continue
			}
			name := tag[0]
			if name == "" && f.Anonymous {
				nested := f.Type
				if nested.Kind() == reflect.Pointer {
					nested = nested.Elem()
				}
				if nested.Kind() == reflect.Struct {
					sub := responseSchema(nested, depth+1, budget)
					fields, _ := sub["properties"].(object)
					for key, v := range fields {
						properties[key] = v
					}
					continue
				}
			}
			if name == "" {
				name = f.Name
			}
			field := responseSchema(f.Type, depth+1, budget)
			if slices.Contains(tag[1:], "string") {
				field = scalar("string")
				if f.Type.Kind() == reflect.Pointer {
					field = alternative(field, "null")
				}
			}
			properties[name] = field
		}
		return object{"type": "object", "properties": properties}
	}
	return primitive(t)
}
