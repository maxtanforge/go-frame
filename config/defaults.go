package config

import (
	"errors"
	"reflect"
	"strings"
)

// Compile sibling relations once, alongside schema validation.
func compileDefaultCaps(root reflect.Type, fields []fieldSpec) ([]defaultCap, error) {
	var caps []defaultCap
	var indices map[string]int
	for i, field := range fields {
		name, ok := root.FieldByIndex(field.index).Tag.Lookup("default_cap")
		if !ok {
			continue
		}
		if !segmentPattern.MatchString(name) {
			return nil, errors.New("config: default_cap requires a sibling path segment")
		}
		if indices == nil {
			indices = make(map[string]int, len(fields))
			for j, candidate := range fields {
				indices[candidate.path] = j
			}
		}
		parent := field.path[:strings.LastIndexByte(field.path, '.')+1]
		bound, ok := indices[parent+name]
		if !ok || bound == i || root.FieldByIndex(fields[bound].index).Type != reflect.TypeFor[int]() || (fields[bound].secret && !field.secret) {
			return nil, errors.New("config: invalid default_cap sibling")
		}
		caps = append(caps, defaultCap{target: i, bound: bound})
	}
	return caps, nil
}
