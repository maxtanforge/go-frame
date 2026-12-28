package request

import (
	"encoding"
	"encoding/json"
	"math"
	"reflect"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/maxtanforge/go-frame/id"
	"github.com/maxtanforge/go-frame/internal/dtofields"
	"github.com/maxtanforge/go-frame/internal/timeinput"
)

// RouteMeta is the non-bindable endpoint marker exposed as router.Meta.
type RouteMeta struct{}

// InputRule configures a scalar at schema preparation. Input uses the input
// tag grammar. First selects the first repeated query/form value. Text runs
// after built-in conversion, before defaults and validation, only for text.
// It must be concurrency-safe. A non-nil error rejects the value without
// disclosing the error text. Omission preserves field presence diagnostics.
type InputRule struct {
	Input string
	First bool
	Text  func(string) (value string, omit bool, err error)
}

type fieldRules struct {
	prepare func(Source, reflect.StructField) InputRule
}

// WithInput returns a copy that selects defaults once per untagged scalar.
// Paths, IDs and JSON string options are excluded. Explicit input tags win.
// Passing nil clears the selection.
func (o Options) WithInput(prepare func(Source, reflect.StructField) InputRule) Options {
	// A non-nil holder distinguishes an explicit reset from inheritance.
	o.input = &fieldRules{prepare: prepare}
	return o
}

type inputPolicy struct {
	dtofields.Input
	location *time.Location
}

var decimalText = regexp.MustCompile("^-?[0-9]+(?:[.][0-9]+)?(?:[eE][+-]?[0-9]+)?$")

func (f *Field) compileInput(sf reflect.StructField, o Options) error {
	raw, ok := sf.Tag.Lookup("input")
	invalid := func() error { return schemaError(sf.Name + ": invalid or conflicting input policy") }
	t := inputType(sf.Type)
	// A slice conversion must be explicit. Group defaults only target scalars.
	array := t.Kind() == reflect.Slice
	if array && ok && o.Source == JSON {
		t = t.Elem()
		if t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		if t == preparedTime || t == preparedDuration {
			return invalid()
		}
	}
	if o.Source == Path || !scalarType(t) || f.StringEncoded || t == reflect.TypeFor[id.ID]() {
		if ok {
			return invalid()
		}
		return nil
	}
	if !ok {
		if o.input == nil || o.input.prepare == nil {
			return nil
		}
		f.rule = o.input.prepare(o.Source, sf)
		if f.rule.First && o.Source == JSON {
			return invalid()
		}
		raw = f.rule.Input
		f.rule.Input = ""
		if raw == "" {
			return nil
		}
	}
	in, valid := dtofields.ParseInput(raw)
	if !valid || raw == "" || !f.acceptsInput(in, t, o.Source, array) {
		return invalid()
	}
	f.Input = raw
	f.policy = inputPolicy{Input: in, location: o.Location}
	if in.Layout != "" && f.policy.location == nil {
		f.policy.location = time.UTC
	}
	return nil
}

func (f *Field) acceptsInput(in dtofields.Input, t reflect.Type, source Source, array bool) bool {
	if in.Text && (array || f.HasDefault || in.Accept != "" || in.Layout != "" || t == preparedTime || f.rule.Text != nil || !reflect.PointerTo(t).Implements(reflect.TypeFor[encoding.TextUnmarshaler]())) {
		return false
	}
	if in.Null != "" && (source != JSON || f.Nullable) {
		return false
	}
	if in.Accept != "" && source != JSON {
		return false
	}
	if in.Layout != "" && t != preparedTime {
		return false
	}
	if array && (in.Empty != "" || in.Accept == "") {
		return false
	}
	switch in.Accept {
	case "":
		return true
	case "millis":
		return in.Layout != ""
	case "integer", "number":
		return t.Kind() == reflect.String
	case "json":
		return !array && t.Kind() == reflect.String && !in.Trim && in.Empty == "" && f.rule.Text == nil
	case "string":
		return t.Kind() >= reflect.Int && t.Kind() <= reflect.Float64 && t.Kind() != reflect.Uintptr
	default:
		return false
	}
}

// normalize runs only after structural limits and duplicate keys have been checked.
func (p inputPolicy) normalize(raw any) (any, bool, bool) {
	if raw == nil {
		return nil, p.Null == "omit", p.Null != "reject"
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
		if p.Accept == "number" || p.Accept == "integer" && !strings.ContainsAny(string(v), ".eE") {
			return string(v), false, true
		}
		return raw, false, true
	default:
		return raw, false, true
	}
	if p.Trim {
		s = strings.TrimSpace(s)
	}
	if s == "" {
		switch p.EmptyMode(false) {
		case "omit":
			return raw, true, true
		case "reject":
			return raw, false, false
		}
	}
	if _, ok := raw.([]string); ok {
		return []string{s}, false, true
	}
	return s, false, true
}

func (f *Field) normalize(raw any, limit int64) (any, bool, bool) {
	if values, ok := raw.([]string); ok && f.rule.First && len(values) > 1 {
		raw = values[:1]
	}
	// Encode only the validated subtree. Decoder.UseNumber preserves decimal
	// tokens, and nil follows normal optional, pointer and null policies.
	if f.policy.Accept == "json" && raw != nil {
		data, err := json.Marshal(raw)
		if err != nil || int64(len(data)) > limit {
			return nil, false, false
		}
		return string(data), false, true
	}
	value, omit, valid := f.policy.normalize(raw)
	if !valid || omit || f.rule.Text == nil {
		return value, omit, valid
	}
	var s string
	switch v := value.(type) {
	case []string:
		if len(v) != 1 {
			return value, false, true
		}
		s = v[0]
	case string:
		s = v
	default:
		return value, false, true
	}
	text, omit, err := f.rule.Text(s)
	if err != nil {
		return nil, false, false
	}
	if omit {
		return nil, true, true
	}
	if int64(len(text)) > limit || !utf8.ValidString(text) {
		return nil, false, false
	}
	if _, ok := value.([]string); ok {
		return []string{text}, false, true
	}
	return text, false, true
}

func (f Field) setText(v reflect.Value, s string) bool {
	if f.policy.Text {
		target := reflect.New(v.Type())
		if target.Interface().(encoding.TextUnmarshaler).UnmarshalText([]byte(s)) != nil {
			return false
		}
		decoded := target.Elem()
		switch decoded.Kind() {
		case reflect.String:
			if !utf8.ValidString(decoded.String()) {
				return false
			}
		case reflect.Float32, reflect.Float64:
			if n := decoded.Float(); math.IsNaN(n) || math.IsInf(n, 0) {
				return false
			}
		}
		v.Set(decoded)
		return true
	}
	if f.policy.Layout == "" {
		return setText(v, s)
	}
	t, ok := timeinput.Parse(s, f.policy.Layout, f.policy.location)
	if !ok {
		return false
	}
	if v.Kind() == reflect.Pointer {
		v.Set(reflect.ValueOf(&t))
	} else {
		v.Set(reflect.ValueOf(t))
	}
	return true
}
