package tags

import (
	"encoding/json"
	"math"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/maxtanforge/go-frame/internal/timeinput"
	"github.com/maxtanforge/go-frame/validation"
)

func (p *Prepared) checkDefault(f reflect.StructField, key, s string, rules []rule) error {
	for _, r := range rules {
		if r.name == "present" {
			return validation.ErrSchema
		}
	}
	input, explicit := f.Tag.Lookup("input")
	if !explicit {
		input = p.options.DefaultInputs[key]
	}
	for opt := range strings.SplitSeq(input, ",") {
		if opt == "accept=json" && (!json.Valid([]byte(s)) || strings.TrimSpace(s) == "null") {
			return validation.ErrSchema
		}
	}
	v, err := defaultValue(f.Type, s, input)
	if err != nil {
		return err
	}
	for _, r := range rules {
		if r.name == "present" || r.name == "dive" {
			return validation.ErrSchema
		}
		if r.name == "omitempty" {
			valid, err := p.evaluate(v.Interface(), "required")
			if err != nil {
				return err
			}
			if !valid {
				return nil
			}
			continue
		}
		valid, err := p.evaluate(v.Interface(), r.expression)
		if err != nil || !valid {
			return validation.ErrSchema
		}
	}
	return nil
}
func defaultValue(t reflect.Type, s, input string) (reflect.Value, error) {
	v := reflect.New(t).Elem()
	if t.Kind() == reflect.Pointer {
		child, err := defaultValue(t.Elem(), s, input)
		if err != nil {
			return v, err
		}
		v.Set(reflect.New(t.Elem()))
		v.Elem().Set(child)
		return v, nil
	}
	if t == reflect.TypeFor[time.Duration]() {
		return v, validation.ErrSchema
	}
	if t == reflect.TypeFor[time.Time]() {
		var layout string
		for option := range strings.SplitSeq(input, ",") {
			if name, found := strings.CutPrefix(option, "time="); found {
				format, ok := timeinput.Layout(name)
				if !ok || layout != "" {
					return v, validation.ErrSchema
				}
				layout = format
			}
		}
		at, ok := timeinput.Parse(s, layout, time.UTC)
		if !ok {
			return v, validation.ErrSchema
		}
		v.Set(reflect.ValueOf(at))
		return v, nil
	}
	switch t.Kind() {
	case reflect.String:
		v.SetString(s)
	case reflect.Bool:
		if s != "true" && s != "false" {
			return v, validation.ErrSchema
		}
		v.SetBool(s == "true")
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if strings.HasPrefix(s, "+") {
			return v, validation.ErrSchema
		}
		n, e := strconv.ParseInt(s, 10, t.Bits())
		if e != nil {
			return v, validation.ErrSchema
		}
		v.SetInt(n)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if strings.HasPrefix(s, "+") {
			return v, validation.ErrSchema
		}
		n, e := strconv.ParseUint(s, 10, t.Bits())
		if e != nil {
			return v, validation.ErrSchema
		}
		v.SetUint(n)
	case reflect.Float32, reflect.Float64:
		n, e := strconv.ParseFloat(s, t.Bits())
		if e != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			return v, validation.ErrSchema
		}
		v.SetFloat(n)
	default:
		return v, validation.ErrSchema
	}
	return v, nil
}
