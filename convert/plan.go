package convert

import (
	"fmt"
	"reflect"
	"sync"
)

type plan []assignment
type assignment struct {
	name     string
	from, to []int
}

type pair struct{ dst, src reflect.Type }

// Keys are static generic type arguments. No request values or caller settings
// enter the cache. Published plans are immutable.
var plans sync.Map // pair -> plan

func lookup(dst, src reflect.Type) (plan, error) {
	key := pair{dst, src}
	if cached, ok := plans.Load(key); ok {
		return cached.(plan), nil
	}
	p, err := compile(dst, src)
	if err != nil {
		return nil, fmt.Errorf("%w: %v -> %v: %w", ErrSchema, src, dst, err)
	}
	actual, _ := plans.LoadOrStore(key, p)
	return actual.(plan), nil
}

func compile(dst, src reflect.Type) (plan, error) {
	if src.Kind() == reflect.Pointer {
		src = src.Elem()
	}
	if src.Kind() != reflect.Struct || dst.Kind() != reflect.Struct {
		return nil, fmt.Errorf("expected a struct source and destination")
	}
	fields := make(map[string]reflect.StructField)
	if err := walk(src, false, func(f reflect.StructField) error {
		fields[f.Name] = f
		return nil
	}); err != nil {
		return nil, err
	}

	var p plan
	err := walk(dst, true, func(d reflect.StructField) error {
		key, ok := d.Tag.Lookup("convert")
		if !ok {
			key = d.Name
		}
		s, ok := fields[key]
		if !ok {
			return fmt.Errorf("field %s: no matching source field", d.Name)
		}
		if s.Type != d.Type {
			return fmt.Errorf("field %s: %v cannot populate %v", d.Name, s.Type, d.Type)
		}
		p = append(p, assignment{name: d.Name, from: s.Index, to: d.Index})
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(p) == 0 {
		return nil, fmt.Errorf("no selected destination fields")
	}
	return p, nil
}

// Visit all promoted fields, including collisions that reflect.VisibleFields
// would silently hide. Only anonymous struct fields are traversed.
func walk(root reflect.Type, destination bool, visit func(reflect.StructField) error) error {
	seen := map[string]bool{}
	active := map[reflect.Type]bool{}
	var descend func(reflect.Type, []int) error
	descend = func(t reflect.Type, path []int) error {
		if active[t] {
			return fmt.Errorf("recursive embedding of %v", t)
		}
		active[t] = true
		defer delete(active, t)
		exported := false
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			if !f.IsExported() {
				continue
			}
			exported = true
			tag, tagged := f.Tag.Lookup("convert")
			ft := f.Type
			if ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
			f.Index = append(path[:len(path):len(path)], i)
			if f.Anonymous && ft.Kind() == reflect.Struct {
				if tag == "-" {
					continue
				}
				if tagged {
					return fmt.Errorf("embedded field %s cannot be renamed", f.Name)
				}
				if err := descend(ft, f.Index); err != nil {
					return err
				}
				continue
			}
			if seen[f.Name] {
				return fmt.Errorf("ambiguous field %s", f.Name)
			}
			seen[f.Name] = true
			if tag == "-" {
				continue
			}
			if err := visit(f); err != nil {
				return err
			}
		}
		// An opaque value (e.g. time.Time) cannot be populated by promotion.
		// Allow empty markers and fields the destination explicitly skipped.
		if destination && len(path) > 0 && !exported && t.NumField() > 0 {
			return fmt.Errorf("no exported fields in %v: use a named field or skip it", t)
		}
		return nil
	}
	return descend(root, nil)
}
