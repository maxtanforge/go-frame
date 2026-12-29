// Package dtofields shares presence declarations between decoding and validation.
package dtofields

import (
	"fmt"
	"reflect"
	"strings"
)

// Indices of optional.Field[T]. Use only after Optional has matched the
// concrete type. Keep this layout checked against the public type in tests.
const (
	PresentIndex = iota
	NullIndex
	ValueIndex
)

// Optional recognizes the framework's three-state input type.
func Optional(t reflect.Type) bool {
	return t.Kind() == reflect.Struct && t.PkgPath() == "github.com/maxtanforge/go-frame/optional" && strings.HasPrefix(t.Name(), "Field[")
}

// Field describes the declared value before pointer or slice handling.
type Field struct {
	Type               reflect.Type
	Optional, Nullable bool
}

// Describe validates the shared field shape. Only named fields unwrap one
// optional.Field. Recursive compilers reject wrappers at every other level.
func Describe(f reflect.StructField) (Field, error) {
	field := Field{Type: f.Type, Optional: Optional(f.Type)}
	if field.Optional {
		if f.Anonymous {
			return Field{}, fmt.Errorf("%s: optional.Field requires a named field", f.Name)
		}
		field.Type = f.Type.Field(ValueIndex).Type
	}
	if raw, ok := f.Tag.Lookup("nullable"); ok {
		if !field.Optional || (raw != "true" && raw != "false") {
			return Field{}, fmt.Errorf("%s: invalid nullable", f.Name)
		}
		field.Nullable = raw == "true"
	}
	return field, nil
}

// SplitRules separates the container rules from those applied to each element.
func SplitRules(raw string) (outer, element string) {
	for rest := raw; rest != ""; {
		rule, tail, _ := strings.Cut(rest, ",")
		if rule == "dive" {
			return strings.TrimSuffix(raw[:len(raw)-len(rest)], ","), tail
		}
		rest = tail
	}
	return raw, ""
}

// HasPresent ignores rules belonging to slice elements.
func HasPresent(raw string) bool {
	outer, _ := SplitRules(raw)
	for rule := range strings.SplitSeq(outer, ",") {
		if rule == "present" {
			return true
		}
	}
	return false
}

// Required reports whether the rules reject an absent field. On a missing
// optional.Field only present executes, even when preceded by omitempty.
func Required(raw string, optional, hasDefault bool) bool {
	if optional {
		return HasPresent(raw)
	}
	for rule := range strings.SplitSeq(raw, ",") {
		switch rule {
		case "present":
			return true
		case "required":
			if !hasDefault {
				return true
			}
		case "ifpresent", "omitempty", "dive":
			return false
		}
	}
	return false
}

// CheckEmbedding rejects promoted hooks before applying JSON visibility.
// A JSON name (including "-") cannot change a Go method set.
func CheckEmbedding(f reflect.StructField, hook reflect.Type) error {
	if f.Anonymous && (f.Type.Implements(hook) || reflect.PointerTo(f.Type).Implements(hook)) {
		return fmt.Errorf("%s: use a named field for a type with custom validation", f.Name)
	}
	return nil
}

// Presence expands an embedding's present tag into field-level present rules.
// Only direct optional fields are selectable. Misspellings fail at registration.
func Presence(f reflect.StructField) (map[string]bool, error) {
	raw, ok := f.Tag.Lookup("present")
	if !ok {
		return nil, nil
	}
	if !f.Anonymous || !f.IsExported() || f.Type.Kind() != reflect.Struct || f.Tag.Get("json") != "" {
		return nil, fmt.Errorf("%s: present requires a flattened value struct", f.Name)
	}
	seen := map[string]bool{}
	for name := range strings.SplitSeq(raw, ",") {
		field, found := f.Type.FieldByName(name)
		if !found || len(field.Index) != 1 || field.Anonymous || !field.IsExported() || !Optional(field.Type) || seen[name] || strings.Split(field.Tag.Get("json"), ",")[0] == "-" || HasPresent(field.Tag.Get("v")) {
			return nil, fmt.Errorf("%s: invalid or repeated present field %q", f.Name, name)
		}
		seen[name] = true
	}
	return seen, nil
}
