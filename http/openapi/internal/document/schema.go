package document

import (
	"encoding"
	"encoding/json"
	"errors"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/maxtanforge/go-frame/id"
	"github.com/maxtanforge/go-frame/internal/dtofields"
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

func inputSchema(p Parameter, in dtofields.Input, includeEnums bool) (object, object) {
	t := p.WireType
	array := t.Kind() == reflect.Slice
	if array {
		t = t.Elem()
	}
	pointer := t.Kind() == reflect.Pointer
	if pointer {
		t = t.Elem()
	}
	s := primitive(t)
	var child object
	switch {
	case t == reflect.TypeFor[id.ID]():
		s = scalar("string")
	case t == reflect.TypeFor[time.Time]():
		s = scalar("integer")
		switch in.Layout {
		case time.DateOnly:
			s = object{"type": "string", "format": "date"}
		case time.DateTime:
			s = scalar("string")
		case time.RFC3339:
			s = object{"type": "string", "format": "date-time"}
		}
	case t.Kind() == reflect.Struct:
		child = object{"type": "object", "properties": object{}}
		s = child
	}
	outer, element := dtofields.SplitRules(p.Rules)
	rules := outer
	if array {
		rules = element
	}
	if !p.StringEncoded && t != reflect.TypeFor[time.Time]() && t != reflect.TypeFor[id.ID]() {
		inputConstraints(s, rules, includeEnums)
		if in.Text {
			s = scalar("string")
		} else if includeEnums && slices.Contains(strings.Split(rules, ","), "enum") {
			values, ok := enumLiterals(t)
			if !ok {
				return nil, nil
			}
			s["enum"] = values
		}
	}
	required := p.Required
	nullable := in.AllowsNull(dtofields.FieldPresence{Rules: p.Rules, Optional: p.Optional, HasDefault: p.HasDefault, Nullable: p.Nullable})
	if in.Accept == "json" {
		if nullable {
			return object{}, nil
		}
		return object{"not": scalar("null")}, nil
	}
	s = wireAlternatives(s, t.Kind(), in, required)
	if array {
		if pointer && p.Source == "json" && !dtofields.Required(element, false, false) {
			s = alternative(s, "null")
		}
		s = object{"type": "array", "items": s}
		// Even when omitempty skips a missing slice, every submitted
		// array must still satisfy the collection's uniqueness rule.
		if slices.Contains(strings.Split(outer, ","), "unique") {
			s["uniqueItems"] = true
		}
		inputConstraints(s, outer, false)
	}
	if nullable {
		s = alternative(s, "null")
	}
	return s, child
}

// Apply constraints to the original type before adding alternate wire types.
// A blank that becomes missing bypasses value constraints such as oneof.
func wireAlternatives(s object, kind reflect.Kind, in dtofields.Input, required bool) object {
	empty := in.EmptyMode(required)
	variants := []object{s}
	if s["type"] == "string" {
		if empty == "reject" {
			if in.Trim {
				s["pattern"] = trimNonSpace
			} else if n, _ := s["minLength"].(int64); n < 1 {
				s["minLength"] = 1
			}
		}
		if in.Trim {
			// Keep literal enums for clients generating a choice list. Only
			// expose the padded spelling when the enum itself was published.
			if values, ok := s["enum"].([]any); ok {
				choices := make([]string, 0, len(values))
				for _, v := range values {
					choices = append(choices, regexp.QuoteMeta(v.(string)))
				}
				pattern := "^" + trimPadding + "(?:" + strings.Join(choices, "|") + ")" + trimPadding + "$"
				variants = append(variants, object{"type": "string", "pattern": pattern})
			}
			if s["minLength"] != nil || s["maxLength"] != nil {
				pattern := trimmedLengthPattern(s, empty == "reject")
				delete(s, "minLength")
				delete(s, "maxLength")
				if len(variants) > 1 {
					// Apply the length check to both literal and padded enum values.
					s = object{"anyOf": variants}
					variants = []object{s}
				}
				s["pattern"] = pattern
			}
		}
	}
	switch in.Accept {
	case "string":
		variants = append(variants, numericText(kind, in.Trim))
	case "integer", "millis":
		variants = append(variants, scalar("integer"))
	case "number":
		variants = append(variants, scalar("number"))
	}
	if empty == "omit" {
		blank := object{"type": "string", "maxLength": 0}
		if in.Trim {
			blank = object{"type": "string", "pattern": "^" + trimPadding + "$"}
		}
		variants = append(variants, blank)
	}
	if len(variants) == 1 {
		return s
	}
	return object{"anyOf": variants}
}

// The Unicode White_Space set used by strings.TrimSpace. Regex engines
// disagree on \s, so use the same explicit set for padding and boundaries.
const trimChars = "\t-\r \u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000"
const trimPadding = "[" + trimChars + "]*"
const trimNonSpace = "[^" + trimChars + "]"

// Count only the span from the first to the last non-space character.
// Zero and one character have no distinct pair of boundaries.
func trimmedLengthPattern(s object, rejectEmpty bool) string {
	const edge = trimNonSpace
	lo, _ := s["minLength"].(int64)
	hi, bounded := s["maxLength"].(int64)
	if rejectEmpty {
		lo = max(lo, 1)
	}
	if bounded && hi < lo {
		return `[^\s\S]` // Unsatisfiable, e.g. len=0 with empty=reject.
	}
	if bounded && hi == 0 {
		return "^" + trimPadding + "$"
	}
	var spans []string
	if lo <= 1 {
		spans = append(spans, edge)
	}
	if !bounded || hi >= 2 {
		upper := ""
		if bounded {
			upper = strconv.FormatInt(hi-2, 10)
		}
		inner := strconv.FormatInt(max(lo-2, 0), 10) + "," + upper
		spans = append(spans, edge+"[\\s\\S]{"+inner+"}"+edge)
	}
	content := "(?:" + strings.Join(spans, "|") + ")" + trimPadding
	if lo == 0 {
		content = "(?:" + content + ")?"
	}
	return "^" + trimPadding + content + "$"
}

func numericText(kind reflect.Kind, trim bool) object {
	pattern := "-?[0-9]+"
	switch kind {
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		pattern = "[0-9]+"
	case reflect.Float32, reflect.Float64:
		pattern = `-?[0-9]+(?:[.][0-9]+)?(?:[eE][+-]?[0-9]+)?`
	}
	if trim {
		pattern = trimPadding + pattern + trimPadding
	}
	return object{"type": "string", "pattern": "^" + pattern + "$"}
}

// Only publish rules with a direct wire equivalent. Quoted enums and
// conditional validation remain application constraints.
func inputConstraints(s object, rules string, includeEnums bool) {
	kind, _ := s["type"].(string)
	for part := range strings.SplitSeq(rules, ",") {
		key, raw, ok := strings.Cut(part, "=")
		if part == "omitempty" {
			return
		}
		if !ok {
			continue
		}
		if key == "oneof" && includeEnums && !strings.ContainsAny(raw, `'"`) {
			if values := enumValues(kind, raw); len(values) > 0 {
				s["enum"] = values
			}
			continue
		}
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			continue
		}
		if (kind == "string" || kind == "array") && n >= 0 {
			suffix := "Length"
			if kind == "array" {
				suffix = "Items"
			}
			switch key {
			case "min", "gte":
				s["min"+suffix] = n
			case "max", "lte":
				s["max"+suffix] = n
			case "len":
				s["min"+suffix], s["max"+suffix] = n, n
			}
			continue
		}
		if kind != "integer" && kind != "number" {
			continue
		}
		switch key {
		case "min", "gte":
			s["minimum"] = n
		case "max", "lte":
			s["maximum"] = n
		case "gt":
			s["exclusiveMinimum"] = n
		case "lt":
			s["exclusiveMaximum"] = n
		}
	}
}

func enumValues(kind, raw string) []any {
	var values []any
	for _, part := range strings.Fields(raw) {
		var value any = part
		switch kind {
		case "integer", "number":
			if !json.Valid([]byte(part)) || !strings.ContainsAny(part[:1], "-0123456789") {
				return nil
			}
			value = json.Number(part)
		case "string":
		default:
			return nil
		}
		if !slices.Contains(values, value) {
			values = append(values, value)
		}
	}
	return values
}

// Read the declared values without invoking JSON or text encoders on them.
func enumLiterals(t reflect.Type) ([]any, bool) {
	values, ok := dtofields.EnumValues(t)
	if !ok {
		return nil, false
	}
	for i, x := range values {
		v := reflect.ValueOf(x)
		switch v.Kind() {
		case reflect.String:
			values[i] = v.String()
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			values[i] = v.Int()
		default:
			values[i] = v.Uint()
		}
	}
	return values, true
}

func implementsEncoder[T any](t reflect.Type) bool {
	iface := reflect.TypeFor[T]()
	return t.Implements(iface) || reflect.PointerTo(t).Implements(iface)
}

func hasEncoder(t reflect.Type) bool {
	return implementsEncoder[json.Marshaler](t) || implementsEncoder[encoding.TextMarshaler](t)
}

func scalarEncoder(t reflect.Type, kind string) bool {
	if implementsEncoder[json.Marshaler](t) {
		return slices.Contains([]string{"string", "number", "integer", "boolean"}, kind)
	}
	// encoding/json always quotes text-only marshalers.
	return kind == "string" && implementsEncoder[encoding.TextMarshaler](t)
}

// Declarations are local to a single generation. Validate them before rendering
// any operation, including types not reached by the selected routes.
func (o Options) responseTypes() (map[reflect.Type]object, error) {
	if len(o.ResponseScalars)+len(o.ResponseEnums) == 0 {
		return nil, nil
	}
	valid := func(t reflect.Type) bool {
		return t != nil && t.Name() != "" && t.Kind() != reflect.Pointer && t.Kind() != reflect.Interface &&
			t != o.MillisTime && t != reflect.TypeFor[time.Time]() && t != reflect.TypeFor[id.ID]() &&
			t != reflect.TypeFor[json.RawMessage]() && t != reflect.TypeFor[json.Number]()
	}
	types := make(map[reflect.Type]object)
	for t, kind := range o.ResponseScalars {
		if !valid(t) || !scalarEncoder(t, kind) {
			return nil, errors.New("openapi: invalid custom response scalar")
		}
		types[t] = scalar(kind)
	}
	for _, t := range o.ResponseEnums {
		if !o.IncludeEnums || !valid(t) || hasEncoder(t) || types[t] != nil {
			return nil, errors.New("openapi: invalid or duplicate response enum or IncludeEnums disabled")
		}
		values, ok := enumLiterals(t)
		if !ok {
			return nil, errors.New("openapi: invalid response EnumValues declaration")
		}
		s := primitive(t)
		s["enum"] = values
		types[t] = s
	}
	return types, nil
}

// Bound recursive or unusually large response shapes. A custom encoder owns
// its entire wire representation, so unknown encoders stay unconstrained.
type responseBuilder struct {
	declared   map[reflect.Type]object
	path       string
	millisTime reflect.Type
	remaining  int
	reason     string
}

func (b *responseBuilder) unknown(reason string) object {
	if b.reason == "" {
		b.reason = reason
	}
	return object{}
}

// Track the first incomplete field, using public JSON names only.
func (b *responseBuilder) child(t reflect.Type, depth int, segment string) object {
	first := b.reason == ""
	s := b.schema(t, depth+1)
	if first && b.reason != "" {
		b.path = segment + b.path
	}
	return s
}

func (b *responseBuilder) schema(t reflect.Type, depth int) object {
	if depth > 16 || b.remaining <= 0 {
		return b.unknown("schema limit exceeded")
	}
	b.remaining--
	if t.Kind() == reflect.Pointer {
		return alternative(b.schema(t.Elem(), depth+1), "null")
	}
	switch t {
	case reflect.TypeFor[id.ID]():
		return scalar("string")
	case b.millisTime:
		return scalar("integer")
	case reflect.TypeFor[time.Time]():
		return object{"type": "string", "format": "date-time"}
	case reflect.TypeFor[json.Number]():
		return scalar("number")
	}
	if declared := b.declared[t]; declared != nil {
		return declared
	}
	if hasEncoder(t) {
		return b.unknown("custom JSON or text encoder")
	}
	switch t.Kind() {
	case reflect.Slice, reflect.Array:
		if t.Kind() == reflect.Slice && t.Elem().Kind() == reflect.Uint8 {
			return alternative(object{"type": "string", "contentEncoding": "base64"}, "null")
		}
		a := object{"type": "array", "items": b.child(t.Elem(), depth, "[]")}
		if t.Kind() == reflect.Slice {
			return alternative(a, "null")
		}
		return a
	case reflect.Map:
		key := t.Key()
		switch key.Kind() {
		case reflect.String, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
			reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		default:
			if !key.Implements(reflect.TypeFor[encoding.TextMarshaler]()) {
				return b.unknown("unsupported map key")
			}
		}
		return alternative(object{"type": "object", "additionalProperties": b.child(t.Elem(), depth, ".*")}, "null")
	case reflect.Struct:
		properties := object{}
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			tag := strings.Split(f.Tag.Get("json"), ",")
			if !f.IsExported() || tag[0] == "-" {
				continue
			}
			if b.remaining <= 0 {
				b.unknown("schema limit exceeded")
				break
			}
			name := tag[0]
			if name == "" && f.Anonymous {
				nested := f.Type
				if nested.Kind() == reflect.Pointer {
					nested = nested.Elem()
				}
				if nested.Kind() == reflect.Struct {
					sub := b.schema(nested, depth+1)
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
			field := b.child(f.Type, depth, "."+name)
			base := f.Type
			if base.Kind() == reflect.Pointer {
				base = base.Elem()
			}
			if slices.Contains(tag[1:], "string") && !hasEncoder(base) && len(primitive(base)) > 0 {
				field = scalar("string")
				if f.Type.Kind() == reflect.Pointer {
					field = alternative(field, "null")
				}
			}
			properties[name] = field
		}
		return object{"type": "object", "properties": properties}
	}
	schema := primitive(t)
	if len(schema) == 0 {
		return b.unknown("unconstrained response type")
	}
	return schema
}
