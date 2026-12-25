package request

import (
	"cmp"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/maxtanforge/go-frame/internal/dtofields"
	"github.com/maxtanforge/go-frame/pagination"
	"github.com/maxtanforge/go-frame/validation"
)

// Source selects one explicit request input source.
type Source string

// Input sources a prepared DTO binds from.
const (
	Query Source = "query"
	JSON  Source = "json"
	Path  Source = "path"
	Form  Source = "form"
)

// Options sets preparation limits. Zero selects the documented defaults.
type Options struct {
	input      *fieldRules
	Pagination pagination.Policy
	Source     Source
	// IgnoreUnknown explicitly selects the default for non-path DTO fields.
	IgnoreUnknown bool
	// RejectUnknown rejects undeclared JSON, query and form keys at every depth.
	// Path fields always match exactly. The two modes are mutually exclusive.
	RejectUnknown                 bool
	Location                      *time.Location
	MaxBytes                      int64
	MaxDepth, MaxItems, MaxFields int
}

// WithDefaults fills unset fields from base. Pagination and the unknown-field
// mode each inherit as one policy. An explicit selector replaces the base selector.
func (o Options) WithDefaults(base Options) Options {
	o.input = cmp.Or(o.input, base.input)
	o.Source = cmp.Or(o.Source, base.Source)
	o.Pagination = cmp.Or(o.Pagination, base.Pagination)
	if !o.IgnoreUnknown && !o.RejectUnknown {
		o.IgnoreUnknown, o.RejectUnknown = base.IgnoreUnknown, base.RejectUnknown
	}
	o.Location = cmp.Or(o.Location, base.Location)
	o.MaxBytes = cmp.Or(o.MaxBytes, base.MaxBytes)
	o.MaxDepth = cmp.Or(o.MaxDepth, base.MaxDepth)
	o.MaxItems = cmp.Or(o.MaxItems, base.MaxItems)
	o.MaxFields = cmp.Or(o.MaxFields, base.MaxFields)
	return o
}

// Field is a read-only snapshot of one field's compiled input declaration.
// Children describe relative struct fields, including slice element structs.
type Field struct {
	GoPath        string
	Path          validation.Path
	Type          reflect.Type
	Rules, Label  string
	Nullable      bool
	Children      []Field
	Index         []int
	Optional      bool
	Default       string
	HasDefault    bool
	StringEncoded bool `json:"-"` // The JSON field uses the ,string option.
	Input         string
	policy        inputPolicy
	pageSize      bool
	pageCurrent   bool
	rule          InputRule
}

// Prepared is an immutable decoder safe for concurrent requests.
type Prepared[T any] struct{ *Schema }

// Schema is a reusable decoder compiled from a concrete DTO type.
type Schema struct {
	typ     reflect.Type
	options Options
	fields  []Field
}

var preparedTime = reflect.TypeFor[time.Time]()
var preparedDuration = reflect.TypeFor[time.Duration]()

func inputType(t reflect.Type) reflect.Type {
	if dtofields.Optional(t) {
		t = t.Field(dtofields.ValueIndex).Type
	}
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t
}
func schemaError(s string) error { return fmt.Errorf("%w: %s", ErrSchema, s) }

// Prepare checks the DTO and compiles names, defaults and bounded nested fields.
func Prepare[T any](o Options) (*Prepared[T], error) {
	p, err := PrepareType(reflect.TypeFor[T](), o, false)
	if err != nil {
		return nil, err
	}
	return &Prepared[T]{p}, nil
}

// PrepareType compiles a DTO for dynamic routing. When splitPath is true,
// fields explicitly tagged path are handled only by the Path decoder.
func PrepareType(t reflect.Type, o Options, splitPath bool) (*Schema, error) {
	if o.IgnoreUnknown && o.RejectUnknown {
		return nil, schemaError("conflicting unknown field policies")
	}
	if o.Source != Query && o.Source != JSON && o.Source != Path && o.Source != Form {
		return nil, schemaError("invalid source")
	}
	if o.Pagination == (pagination.Policy{}) {
		o.Pagination = pagination.DefaultPolicy()
	}
	if o.Pagination.Validate() != nil {
		return nil, schemaError("invalid pagination policy")
	}
	if o.MaxBytes < 0 || o.MaxDepth < 0 || o.MaxItems < 0 || o.MaxFields < 0 {
		return nil, schemaError("limits must be positive")
	}
	if o.MaxBytes == 0 {
		o.MaxBytes = 4096
		if o.Source == JSON {
			o.MaxBytes = 1 << 20
		}
	}
	if o.MaxDepth == 0 {
		o.MaxDepth = 16
	}
	if o.MaxItems == 0 {
		o.MaxItems = 1000
	}
	if o.MaxFields == 0 {
		o.MaxFields = 64
	}
	if t == nil || t.Kind() != reflect.Struct {
		return nil, schemaError("DTO must be a struct")
	}
	count := 0
	fs, e := prepareFields(t, o, map[reflect.Type]bool{}, 0, &count, splitPath)
	if e != nil {
		return nil, e
	}
	// Only retain compiled rules, never the selector or its captured state.
	o.input = nil
	return &Schema{t, o, fs}, nil
}
func prepareFields(t reflect.Type, o Options, seen map[reflect.Type]bool, depth int, count *int, splitPath bool) ([]Field, error) {
	// Only a direct, named optional.Field is unwrapped by the field binder.
	// Never compile its implementation fields as client-controlled properties.
	if dtofields.Optional(t) {
		return nil, schemaError("optional.Field must be a named DTO field, not a root, pointer, element or nested wrapper")
	}
	if seen[t] || depth >= o.MaxDepth {
		return nil, schemaError("recursive or overly deep DTO")
	}
	seen[t] = true
	defer delete(seen, t)
	fs := []Field{}
	names := map[string]bool{}
	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		presence, err := dtofields.Presence(sf)
		if err != nil {
			return nil, schemaError(err.Error())
		}
		if presence != nil && o.Source != JSON && !(splitPath && o.Source == Path) {
			return nil, schemaError(sf.Name + ": present requires JSON")
		}
		if sf.Anonymous && sf.Type == reflect.TypeFor[RouteMeta]() {
			continue
		}
		if splitPath {
			_, isPath := sf.Tag.Lookup("path")
			if isPath != (o.Source == Path) {
				continue
			}
		}
		if o.Source == JSON {
			for _, tag := range []string{"query", "form", "path"} {
				if name, ok := sf.Tag.Lookup(tag); ok && name != "-" && sf.Tag.Get("json") == "" {
					return nil, schemaError(sf.Name + ": " + tag + " cannot be bound from JSON")
				}
			}
		}
		if _, ok := sf.Tag.Lookup("validate"); ok {
			return nil, schemaError(sf.Name + ": use v instead of validate")
		}
		if _, ok := sf.Tag.Lookup("default"); ok {
			return nil, schemaError(sf.Name + ": use d instead of default")
		}
		if err := dtofields.CheckEmbedding(sf, reflect.TypeFor[interface{ Validate(*validation.Context) }]()); err != nil {
			return nil, schemaError(err.Error())
		}
		jt := strings.Split(sf.Tag.Get("json"), ",")
		if jt[0] == "-" {
			for _, tag := range []string{"d", "v", "query", "form", "path", "nullable", "input"} {
				if _, ok := sf.Tag.Lookup(tag); ok {
					return nil, schemaError(sf.Name + ": excluded field has tags")
				}
			}
			continue
		}
		if sf.Anonymous && dtofields.Optional(sf.Type) {
			return nil, schemaError(sf.Name + ": optional.Field requires a named field")
		}
		if !sf.IsExported() {
			return nil, schemaError(sf.Name + ": field is not writable")
		}
		if sf.Anonymous && sf.Type.Kind() == reflect.Struct && sf.Tag.Get("json") == "" && sf.Tag.Get(string(o.Source)) == "" {
			// Flattened reusable value structs cannot carry container rules or custom validation.
			for _, tag := range []string{"v", "d", "label", "nullable", "input"} {
				if _, ok := sf.Tag.Lookup(tag); ok {
					return nil, schemaError(sf.Name + ": tags on flattened embedding unsupported")
				}
			}
			children, e := prepareFields(sf.Type, o, seen, depth+1, count, false)
			if e != nil {
				return nil, e
			}
			for _, c := range children {
				if presence[c.GoPath] {
					c.Rules = strings.TrimSuffix("present,"+c.Rules, ",")
				}
				c.Index = append([]int{i}, c.Index...)
				c.GoPath = sf.Name + "." + c.GoPath
				n := c.Path[0].(string)
				if names[n] {
					return nil, schemaError("duplicate name " + n)
				}
				names[n] = true
				fs = append(fs, c)
			}
			continue
		}
		*count++
		if *count > o.MaxFields {
			return nil, schemaError("too many fields")
		}
		name := snakeName(sf.Name)
		if jt[0] != "" {
			name = jt[0]
		}
		if o.Source != JSON {
			if n, ok := sf.Tag.Lookup(string(o.Source)); ok {
				name = n
			}
		}
		if !namePattern.MatchString(name) || names[name] {
			return nil, schemaError(sf.Name + ": invalid or duplicate name")
		}
		names[name] = true
		f := Field{GoPath: sf.Name, Path: validation.Path{name}, Type: sf.Type, Rules: sf.Tag.Get("v"), Label: sf.Tag.Get("label"), Index: []int{i}, Optional: dtofields.Optional(sf.Type)}
		if f.Label == "" {
			f.Label = name
		}
		if !validation.ValidIssue(validation.Issue{Path: f.Path, Code: "type", Message: f.Label + "格式不正确"}) {
			return nil, schemaError(sf.Name + ": invalid label")
		}
		f.Default, f.HasDefault = sf.Tag.Lookup("d")
		if t == reflect.TypeFor[pagination.Input]() {
			f.Default, f.HasDefault = "1", true
			f.pageCurrent = sf.Name == "Current"
			if sf.Name == "Size" {
				f.pageSize = true
				f.Default = strconv.FormatInt(o.Pagination.DefaultSize, 10)
				f.Rules += ",lte=" + strconv.FormatInt(o.Pagination.MaxSize, 10)
			}
		}
		if n, ok := sf.Tag.Lookup("nullable"); ok {
			if !f.Optional || (n != "true" && n != "false") {
				return nil, schemaError(sf.Name + ": invalid nullable")
			}
			f.Nullable = n == "true"
		}
		for _, j := range jt[1:] {
			if j == "string" {
				f.StringEncoded = true
			} else if j != "omitempty" && j != "omitzero" && j != "" {
				return nil, schemaError(sf.Name + ": unsupported JSON option")
			}
		}
		typ := inputType(sf.Type)
		if typ == preparedDuration {
			return nil, schemaError(sf.Name + ": duration requires explicit unit integer")
		}
		if sf.Type.Kind() == reflect.Pointer && typ.Kind() == reflect.Pointer {
			return nil, schemaError(sf.Name + ": multiple pointers unsupported")
		}
		if f.Optional && o.Source != JSON {
			return nil, schemaError(sf.Name + ": optional requires JSON")
		}
		if typ.Kind() == reflect.Slice {
			if o.Source == Path {
				return nil, schemaError(sf.Name + ": path slice unsupported")
			}
			typ = typ.Elem()
			if typ.Kind() == reflect.Pointer {
				typ = typ.Elem()
			}
		}
		if typ == preparedDuration {
			return nil, schemaError(sf.Name + ": duration requires explicit unit integer")
		}
		if typ.Kind() == reflect.Struct && typ != preparedTime {
			if o.Source != JSON {
				return nil, schemaError(sf.Name + ": nested text DTO unsupported")
			}
			children, e := prepareFields(typ, o, seen, depth+1, count, false)
			if e != nil {
				return nil, e
			}
			f.Children = children
		} else if !scalarType(typ) {
			return nil, schemaError(sf.Name + ": unsupported type")
		}
		if f.StringEncoded && (!scalarType(inputType(sf.Type)) || inputType(sf.Type) == preparedTime) {
			return nil, schemaError(sf.Name + ": string option requires scalar")
		}
		if err := f.compileInput(sf, o); err != nil {
			return nil, err
		}
		if f.HasDefault {
			if o.Source == Path || f.Optional || !scalarType(inputType(sf.Type)) {
				return nil, schemaError(sf.Name + ": default requires scalar")
			}
			for _, r := range strings.Split(f.Rules, ",") {
				if r == "present" {
					return nil, schemaError(sf.Name + ": present conflicts with default")
				}
			}
			if f.policy.Accept == "json" {
				if !validJSONDefault(f.Default, o, depth+1) {
					return nil, schemaError(sf.Name + ": invalid JSON default")
				}
			}
			v := reflect.New(sf.Type).Elem()
			if !f.setText(v, f.Default) {
				return nil, schemaError(sf.Name + ": invalid default")
			}
		}
		fs = append(fs, f)
	}
	return fs, nil
}
func scalarType(t reflect.Type) bool {
	if t == preparedTime {
		return true
	}
	switch t.Kind() {
	case reflect.String, reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64:
		return true
	}
	return false
}
func snakeName(s string) string {
	r := []rune(s)
	var b strings.Builder
	for i, c := range r {
		if unicode.IsUpper(c) && i > 0 && (unicode.IsLower(r[i-1]) || unicode.IsDigit(r[i-1]) || (i+1 < len(r) && unicode.IsLower(r[i+1]) && !(i+1 == len(r)-1 && r[i+1] == 's'))) {
			b.WriteByte('_')
		}
		b.WriteRune(unicode.ToLower(c))
	}
	return b.String()
}

// DefaultInputs returns effective input tags for defaulted fields, keyed by
// Go path. A wrapper such as Body can supply its field name as prefix.
func (p *Schema) DefaultInputs(prefix string) map[string]string {
	var out map[string]string
	var collect func([]Field, string)
	collect = func(fields []Field, parent string) {
		for _, f := range fields {
			if !f.HasDefault && len(f.Children) == 0 {
				continue
			}
			key := joinGo(parent, f.GoPath)
			if f.HasDefault && f.Input != "" {
				if out == nil {
					out = make(map[string]string)
				}
				out[key] = f.Input
			}
			if len(f.Children) > 0 {
				if f.WireType().Kind() == reflect.Slice {
					key += "[]"
				}
				collect(f.Children, key)
			}
		}
	}
	collect(p.fields, prefix)
	return out
}

// Fields returns a recursively independent metadata snapshot.
func (p *Schema) Fields() []Field { return copyFields(p.fields) }
func copyFields(fs []Field) []Field {
	out := append([]Field{}, fs...)
	for i := range out {
		out[i].Path = append(validation.Path{}, fs[i].Path...)
		out[i].Index = append([]int{}, fs[i].Index...)
		out[i].Children = copyFields(fs[i].Children)
		out[i].rule = InputRule{}
	}
	return out
}

// Pagination returns the effective policy when a pagination.Input is present.
func (p *Schema) Pagination() (pagination.Policy, bool) {
	return p.options.Pagination, hasPagination(p.fields)
}
func hasPagination(fields []Field) bool {
	for _, f := range fields {
		if f.pageSize || hasPagination(f.Children) {
			return true
		}
	}
	return false
}

// WireType returns the input type after unwrapping optional fields and JSON strings.
// Per-field conversions and nullability are represented separately.
func (f Field) WireType() reflect.Type {
	if f.StringEncoded {
		return reflect.TypeFor[string]()
	}
	return inputType(f.Type)
}
