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
		outer, _, _ := strings.Cut(","+field.Tag.Get("v")+",", ",dive,")
		if !found || len(field.Index) != 1 || field.Anonymous || !field.IsExported() || !Optional(field.Type) || seen[name] || strings.Split(field.Tag.Get("json"), ",")[0] == "-" || strings.Contains(outer+",", ",present,") {
			return nil, fmt.Errorf("%s: invalid or repeated present field %q", f.Name, name)
		}
		seen[name] = true
	}
	return seen, nil
}
