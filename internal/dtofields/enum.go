package dtofields

import (
	"reflect"
	"unicode/utf8"
)

// EnumValues takes a snapshot of the declaration on the zero value of T.
// The type must declare a deterministic value method EnumValues() []T.
func EnumValues(t reflect.Type) ([]any, bool) {
	switch t.Kind() {
	case reflect.String, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
	default:
		return nil, false
	}
	m := reflect.Zero(t).MethodByName("EnumValues")
	if !m.IsValid() || m.Type().NumIn() != 0 || m.Type().NumOut() != 1 || m.Type().Out(0) != reflect.SliceOf(t) {
		return nil, false
	}
	list := m.Call(nil)[0]
	if list.Len() == 0 {
		return nil, false
	}
	out := make([]any, list.Len())
	seen := make(map[any]bool, len(out))
	for i := range out {
		value := list.Index(i)
		k := value.Interface()
		if seen[k] || (t.Kind() == reflect.String && !utf8.ValidString(value.String())) {
			return nil, false
		}
		seen[k] = true
		out[i] = k
	}
	return out, true
}
