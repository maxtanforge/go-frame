package tags

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"

	"github.com/go-playground/validator/v10"
	"github.com/maxtanforge/go-frame/internal/dtofields"
	"github.com/maxtanforge/go-frame/validation"
)

// Options configures immutable public messages. Overrides use Go field path +
// "." + rule, for example Name.required. Wildcard keys such as *.utf16max
// can reference the static {label} and numeric {param} at preparation time.
type Options struct {
	// DefaultInputs supplies effective input policies for untagged defaults
	// from the prepared decoder. Explicit DTO tags take precedence.
	DefaultInputs                                           map[string]string
	Language                                                string
	Messages                                                map[string]string
	MaxWork, MaxCustomIssues, MaxDepth, MaxFields, MaxRules int
}

// WithDefaults inherits unset validation limits and language. Message keys
// override base individually. A non-nil empty map clears inherited messages.
// DefaultInputs belongs to the concrete decoder, never to a parent group.
func (o Options) WithDefaults(base Options) Options {
	o.Language = cmp.Or(o.Language, base.Language)
	o.MaxWork = cmp.Or(o.MaxWork, base.MaxWork)
	o.MaxCustomIssues = cmp.Or(o.MaxCustomIssues, base.MaxCustomIssues)
	o.MaxDepth = cmp.Or(o.MaxDepth, base.MaxDepth)
	o.MaxFields = cmp.Or(o.MaxFields, base.MaxFields)
	o.MaxRules = cmp.Or(o.MaxRules, base.MaxRules)
	switch {
	case o.Messages == nil:
		o.Messages = maps.Clone(base.Messages)
	case len(o.Messages) == 0 || len(base.Messages) == 0:
		o.Messages = maps.Clone(o.Messages)
	default:
		messages := maps.Clone(base.Messages)
		maps.Copy(messages, o.Messages)
		o.Messages = messages
	}
	return o
}

// ErrLimit rejects workloads that cannot be validated completely.
var ErrLimit = validation.ErrLimit

type rule struct {
	name, param, expression, message string
	limit                            int
	children                         []rule
	enum                             map[any]struct{}
}
type fieldPlan struct {
	nullable          bool
	index             []int
	name, label, wire string
	rules             []rule
	node              *valuePlan
}
type customValidator interface {
	Validate(*validation.Context)
}

// Method types include the receiver. Reject legacy Validate() error and
// malformed context hooks without claiming unrelated domain methods.
func validationSignature(t reflect.Type) bool {
	if t.NumIn() == 1 {
		return t.NumOut() == 1 && t.Out(0) == reflect.TypeFor[error]()
	}
	return t.In(1) == reflect.TypeFor[*validation.Context]() || t.In(1) == reflect.TypeFor[validation.Context]()
}

type valuePlan struct {
	validatesSelf bool
	hasCustom     bool // includes nested fields and slice elements
	typ           reflect.Type
	optional      bool
	fields        []fieldPlan
	elem          *valuePlan
}

// Prepared is an immutable compiled validation plan, safe for concurrent use.
type Prepared struct {
	root          *valuePlan
	engine        *validator.Validate
	options       Options
	fieldCount    int
	fieldMessages map[string]string
	objects       map[string]*valuePlan
}

// Prepare compiles one DTO type; declaration errors fail here, not per request.
func Prepare(typ reflect.Type, options ...Options) (*Prepared, error) {
	p := &Prepared{engine: validator.New(validator.WithRequiredStructEnabled())}
	if len(options) > 1 {
		return nil, validation.ErrSchema
	}
	if len(options) == 1 {
		p.options = options[0]
	}
	if p.options.MaxWork < 0 || p.options.MaxCustomIssues < 0 || p.options.MaxDepth < 0 || p.options.MaxFields < 0 || p.options.MaxRules < 0 {
		return nil, validation.ErrSchema
	}
	if p.options.MaxWork == 0 {
		p.options.MaxWork = 65536
	}
	if p.options.MaxCustomIssues == 0 {
		p.options.MaxCustomIssues = 4096
	}
	if p.options.MaxDepth == 0 {
		p.options.MaxDepth = 16
	}
	if p.options.MaxFields == 0 {
		p.options.MaxFields = 64
	}
	if p.options.MaxRules == 0 {
		p.options.MaxRules = 32
	}
	if p.options.Language != "" && p.options.Language != "zh" && p.options.Language != "en" {
		return nil, validation.ErrSchema
	}
	msgs := map[string]string{}
	for k, v := range p.options.Messages {
		if !validation.ValidIssue(validation.Issue{Code: "validation", Message: v}) {
			return nil, validation.ErrSchema
		}
		if name, wild := strings.CutPrefix(k, "*."); wild && !validTemplate(name, v) {
			return nil, validation.ErrSchema
		}
		msgs[k] = v
	}
	p.options.Messages = msgs
	if typ == nil {
		return nil, validation.ErrSchema
	}
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	if typ.Kind() != reflect.Struct {
		return nil, validation.ErrSchema
	}
	var err error
	p.root, err = p.compile(typ, map[reflect.Type]bool{}, 0, "")
	p.options.DefaultInputs = nil
	return p, err
}

func baseType(t reflect.Type) reflect.Type {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if dtofields.Optional(t) {
		f, _ := t.FieldByName("Value")
		return baseType(f.Type)
	}
	return t
}
func (p *Prepared) compile(t reflect.Type, stack map[reflect.Type]bool, depth int, prefix string) (*valuePlan, error) {
	if depth > p.options.MaxDepth {
		return nil, validation.ErrSchema
	}
	n := &valuePlan{typ: t}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	// Named fields unwrap exactly one optional.Field before recursion.
	if dtofields.Optional(t) {
		return nil, fmt.Errorf("%w: optional.Field requires a named DTO field", validation.ErrSchema)
	}
	// custom visits addressable values after unwrapping pointers and optional fields.
	custom := reflect.TypeFor[customValidator]()
	if ptr := reflect.PointerTo(t); ptr.Implements(custom) {
		n.validatesSelf, n.hasCustom = true, true
	} else if method, found := ptr.MethodByName("Validate"); found && validationSignature(method.Type) {
		return nil, fmt.Errorf("%w: %v.Validate must have signature Validate(*validation.Context)", validation.ErrSchema, t)
	}
	if t == reflect.TypeFor[time.Time]() {
		return n, nil
	}
	if t.Kind() == reflect.Slice {
		elem, err := p.compile(t.Elem(), stack, depth+1, prefix+"[]")
		if err != nil {
			return nil, err
		}
		n.elem = elem
		n.hasCustom = n.validatesSelf || elem.hasCustom
		return n, nil
	}
	if t.Kind() != reflect.Struct {
		switch t.Kind() {
		case reflect.String, reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64:
			return n, nil
		}
		return nil, validation.ErrSchema
	}
	if stack[t] {
		return nil, validation.ErrSchema
	}
	if prefix != "" {
		if p.objects == nil {
			p.objects = make(map[string]*valuePlan)
		}
		p.objects[prefix] = n
	}
	stack[t] = true
	defer delete(stack, t)
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		presence, err := dtofields.Presence(f)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", validation.ErrSchema, err)
		}
		if _, ok := f.Tag.Lookup("validate"); ok {
			return nil, validation.ErrSchema
		}
		if err := dtofields.CheckEmbedding(f, custom); err != nil {
			return nil, fmt.Errorf("%w: %w", validation.ErrSchema, err)
		}
		if strings.Split(f.Tag.Get("json"), ",")[0] == "-" {
			continue
		}
		// Flattened embeds support reusable fields, not container rules or custom callbacks.
		if f.Anonymous && f.Tag.Get("json") == "" {
			for _, tag := range []string{"v", "d", "label", "nullable", "msg"} {
				if _, ok := f.Tag.Lookup(tag); ok {
					return nil, validation.ErrSchema
				}
			}
		}
		if f.PkgPath != "" {
			return nil, validation.ErrSchema
		}
		if !(f.Anonymous && f.Tag.Get("json") == "") {
			p.fieldCount++
		}
		if p.fieldCount > p.options.MaxFields {
			return nil, validation.ErrSchema
		}
		decl, err := dtofields.Describe(f)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", validation.ErrSchema, err)
		}
		key := join(prefix, f.Name)
		if msg, ok := f.Tag.Lookup("msg"); ok {
			if strings.TrimSpace(msg) == "" || !validation.ValidIssue(validation.Issue{Code: "validation", Message: msg}) {
				return nil, fmt.Errorf("%w: invalid msg for %s", validation.ErrSchema, key)
			}
			if p.fieldMessages == nil {
				p.fieldMessages = map[string]string{}
			}
			p.fieldMessages[key] = msg
		}
		child, err := p.compile(decl.Type, stack, depth+1, key)
		if err != nil {
			return nil, err
		}
		child.optional = decl.Optional
		n.hasCustom = n.hasCustom || child.hasCustom
		rs, err := p.rules(f.Tag.Get("v"), f.Type)
		if err != nil {
			return nil, fmt.Errorf("%w: %s.%s", validation.ErrSchema, t.Name(), f.Name)
		}
		if d, ok := f.Tag.Lookup("d"); ok {
			if len(rs) > 0 && rs[0].name == "ifpresent" {
				return nil, fmt.Errorf("%w: conditional default for %s", validation.ErrSchema, f.Name)
			}
			if err := p.checkDefault(f, key, d, rs); err != nil {
				return nil, fmt.Errorf("%w: invalid default for %s", validation.ErrSchema, f.Name)
			}
		}
		label := f.Tag.Get("label")
		if label == "" {
			label = fieldName(f)
		}
		if !validation.ValidIssue(validation.Issue{Code: "validation", Message: label}) {
			return nil, validation.ErrSchema
		}
		if err := p.prepareMessages(rs, label); err != nil {
			return nil, fmt.Errorf("%w: invalid message for %s", err, key)
		}
		if f.Anonymous && f.Tag.Get("json") == "" && len(rs) == 0 {

			for _, nested := range child.fields {
				if presence[nested.name] {
					if len(nested.rules) >= p.options.MaxRules {
						return nil, validation.ErrSchema
					}
					required := []rule{{name: "present"}}
					if err := p.prepareMessages(required, nested.label); err != nil {
						return nil, err
					}
					nested.rules = append(required, nested.rules...)
				}
				nested.index = append([]int{i}, nested.index...)
				nested.name = f.Name + "." + nested.name
				n.fields = append(n.fields, nested)
			}
			continue
		}
		n.fields = append(n.fields, fieldPlan{index: []int{i}, name: f.Name, label: label, wire: fieldName(f), rules: rs, node: child, nullable: decl.Nullable})
	}
	return n, nil
}
func (p *Prepared) rules(raw string, t reflect.Type) ([]rule, error) {
	if raw == "" {
		return nil, nil
	}
	parts := strings.Split(raw, ",")
	if len(parts) > p.options.MaxRules {
		return nil, validation.ErrSchema
	}
	t = baseType(t)
	out := []rule{}
	hasEnum, hasOneOf, hasUnique := false, false, false
	for i, part := range parts {
		pair := strings.SplitN(part, "=", 2)
		r := rule{name: pair[0], expression: part}
		if len(pair) == 2 {
			r.param = pair[1]
		}
		if r.name == "dive" {
			if t.Kind() != reflect.Slice || len(pair) != 1 {
				return nil, validation.ErrSchema
			}
			var err error
			r.children, err = p.rules(strings.Join(parts[i+1:], ","), t.Elem())
			if err != nil {
				return nil, err
			}
			return append(out, r), nil
		}
		switch r.name {
		case "ifpresent":
			if i != 0 || len(parts) < 2 || len(pair) != 1 || dtofields.HasPresent(raw) {
				return nil, validation.ErrSchema
			}
			out = append(out, r)
			continue
		case "utf16max", "bytesmax":
			n, err := strconv.ParseUint(r.param, 10, 31)
			if err != nil || t.Kind() != reflect.String {
				return nil, validation.ErrSchema
			}
			r.limit = int(n)
			out = append(out, r)
			continue
		case "unique":
			if hasUnique || len(pair) != 1 || t.Kind() != reflect.Slice || !uniqueKind(t.Elem().Kind()) {
				return nil, validation.ErrSchema
			}
			hasUnique = true
			out = append(out, r)
			continue
		case "present", "required", "omitempty":
			if len(pair) != 1 {
				return nil, validation.ErrSchema
			}
		case "email", "uuid":
			if t.Kind() != reflect.String || len(pair) != 1 {
				return nil, validation.ErrSchema
			}
		case "enum":
			if hasEnum || hasOneOf {
				return nil, validation.ErrSchema
			}
			hasEnum = true
			if len(pair) != 1 {
				return nil, validation.ErrSchema
			}
			values, ok := dtofields.EnumValues(t)
			if !ok {
				return nil, validation.ErrSchema
			}
			r.enum = make(map[any]struct{}, len(values))
			for _, value := range values {
				r.enum[value] = struct{}{}
			}
			out = append(out, r)
			continue
		case "oneof":
			if hasEnum {
				return nil, validation.ErrSchema
			}
			hasOneOf = true
			if r.param == "" || !(t.Kind() == reflect.String || isNumber(t.Kind())) {
				return nil, validation.ErrSchema
			}
			if isNumber(t.Kind()) {
				for _, part := range strings.Fields(r.param) {
					var err error
					switch t.Kind() {
					case reflect.Float32, reflect.Float64:
						var f float64
						f, err = strconv.ParseFloat(part, t.Bits())
						if math.IsNaN(f) || math.IsInf(f, 0) {
							err = validation.ErrSchema
						}
					case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
						_, err = strconv.ParseUint(part, 10, t.Bits())
					default:
						_, err = strconv.ParseInt(part, 10, t.Bits())
					}
					if err != nil {
						return nil, validation.ErrSchema
					}
				}
			}
		case "min", "max", "len", "gt", "gte", "lt", "lte":
			v, err := strconv.ParseFloat(r.param, 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, validation.ErrSchema
			}
			if !isNumber(t.Kind()) && t.Kind() != reflect.String && t.Kind() != reflect.Slice {
				return nil, validation.ErrSchema
			}
			if t.Kind() != reflect.Float32 && t.Kind() != reflect.Float64 {
				if _, err := strconv.ParseInt(r.param, 10, 64); err != nil {
					return nil, validation.ErrSchema
				}
			}
		default:
			return nil, validation.ErrSchema
		}
		if r.name != "present" && r.name != "omitempty" {
			if err := p.probe(reflect.Zero(t).Interface(), part); err != nil {
				return nil, err
			}
		}
		out = append(out, r)
	}
	return out, nil
}
func isNumber(k reflect.Kind) bool {
	return k >= reflect.Int && k <= reflect.Float64 && k != reflect.Uintptr
}
func (p *Prepared) probe(value any, tag string) error { _, err := p.evaluate(value, tag); return err }

// evaluate recovers only third-party configuration panics, never user callbacks.
func (p *Prepared) evaluate(value any, tag string) (valid bool, err error) {
	defer func() {
		if recover() != nil {
			valid = false
			err = validation.ErrSchema
		}
	}()
	e := p.engine.Var(value, tag)
	if e == nil {
		return true, nil
	}
	if _, ok := e.(validator.ValidationErrors); !ok { //nolint:errorlint // 引擎自身输出,无包装层
		return false, validation.ErrSchema
	}
	return false, nil
}

// BindingIssues returns a snapshot of decoder issues with static field messages
// applied. Use the same states as Collect. Ambiguous paths keep the original
// message; rule codes and public wire paths are never changed.
func (p *Prepared) BindingIssues(bound *validation.Errors, states map[string]validation.FieldState) []validation.Issue {
	issues := bound.Issues()
	if p == nil || len(issues) == 0 || len(p.options.Messages) == 0 && len(p.fieldMessages) == 0 {
		return issues
	}
	// A Go field path may include flattened embeddings and collection indices.
	// Index only rejected fields, using the structured wire path for matching.
	fields := make(map[string]string)
	for key, state := range states {
		if !state.Invalid || len(state.Path) == 0 {
			continue
		}
		path, err := json.Marshal(state.Path)
		if err != nil {
			continue
		}
		if _, exists := fields[string(path)]; exists {
			fields[string(path)] = ""
		} else {
			fields[string(path)] = key
		}
	}
	for i, issue := range issues {
		path, err := json.Marshal(issue.Path)
		if err != nil {
			continue
		}
		field := fields[string(path)]
		if field == "" {
			continue
		}
		rule := issue.Code
		switch rule {
		case "min":
			rule = "gte"
		case "max":
			rule = "lte"
		}
		if states[field].Null && rule == "type" {
			if msg := p.override(field, "nullable"); msg != "" {
				issues[i].Message = msg
				continue
			}
		}
		if msg := p.override(field, rule); msg != "" {
			issues[i].Message = msg
		}
	}
	return issues
}

// Validate collects field diagnostics followed by custom diagnostics.
func (p *Prepared) Validate(value any, states map[string]validation.FieldState) error {
	fields, custom := p.Collect(value, states)
	// Each phase already returns an immutable error snapshot.
	if custom == nil {
		return fields
	}
	if fields == nil {
		return custom
	}
	first, ok := fields.(*validation.Errors) //nolint:errorlint // Only direct issue collections may be combined.
	if !ok || errors.Is(first, validation.ErrSchema) {
		return fields
	}
	second, ok := custom.(*validation.Errors) //nolint:errorlint // Keep wrapped failures private.
	if !ok || errors.Is(second, validation.ErrSchema) {
		return custom
	}
	return validation.NewErrors(append(first.Issues(), second.Issues()...)...)
}

// Collect separates field-rule errors from custom errors. A nil state map
// validates a directly constructed DTO as supplied input.
func (p *Prepared) Collect(value any, states map[string]validation.FieldState) (error, error) {
	if p == nil || p.root == nil {
		return validation.ErrSchema, nil
	}
	v := reflect.ValueOf(value)
	for v.IsValid() && v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return validation.ErrSchema, nil
		}
		v = v.Elem()
	}
	if !v.IsValid() || v.Type() != baseType(p.root.typ) {
		return validation.ErrSchema, nil
	}
	if !v.CanAddr() {
		addressable := reflect.New(v.Type()).Elem()
		addressable.Set(v)
		v = addressable
	}
	budget := p.options.MaxWork
	if !p.workload(p.root, v, &budget) {
		return ErrLimit, nil
	}
	if states == nil {
		states = map[string]validation.FieldState{}
		p.states(p.root, v, "", nil, states)
	}
	// Validate the caller's metadata even when all rules pass and no
	// mutable issue collector is needed.
	for _, state := range states {
		if !validation.ValidIssue(validation.Issue{Path: state.Path, Code: "validation", Message: state.Label}) {
			return validation.ErrSchema, nil
		}
	}
	checks := fieldChecks{states: states, limit: p.options.MaxWork}
	p.walk(p.root, v, "", &checks)
	var fieldErr error
	if checks.issues != nil {
		fieldErr = checks.issues.Err()
	}
	if !p.root.hasCustom {
		return fieldErr, nil
	}
	if fieldErr != nil && !errors.Is(fieldErr, validation.ErrInvalid) {
		return fieldErr, nil
	}
	customStates, err := p.customStates(states, checks.issues, budget)
	if err != nil {
		return fieldErr, err
	}
	custom := validation.NewContext(customStates, p.options.MaxCustomIssues)
	p.custom(p.root, v, "", customStates, custom)
	return fieldErr, custom.Err()
}

// Only custom validators can ask about descendants of an absent object.
// Delay adding those paths until after tag checks. Never synthesize array
// elements, materialize DTO values, or mutate a caller's state map.
func (p *Prepared) customStates(states map[string]validation.FieldState, c *validation.Context, budget int) (map[string]validation.FieldState, error) {
	if c == nil && len(p.objects) == 0 {
		return states, nil
	}
	var out map[string]validation.FieldState
	for name, s := range states {
		if c != nil && !s.Invalid && c.Invalid(name) {
			if out == nil {
				out = copyStates(states)
			}
			s.Invalid = true
			out[name] = s
		}
		if s.Decoded || len(p.objects) == 0 {
			continue
		}
		key := name
		if strings.IndexByte(key, '[') >= 0 {
			key = arrayIndex.ReplaceAllString(key, "[]")
		}
		if obj := p.objects[key]; obj != nil && len(obj.fields) > 0 {
			if out == nil {
				out = copyStates(states)
			}
			if !obj.addAbsent(out, name, s.Path, &budget) {
				return nil, ErrLimit
			}
		}
	}
	if out == nil {
		return states, nil
	}
	return out, nil
}

// A shallow copy is sufficient: customStates only writes flags and adds
// new paths. maps.Clone would force even a small input map onto the heap.
func copyStates(states map[string]validation.FieldState) map[string]validation.FieldState {
	out := make(map[string]validation.FieldState, len(states))
	maps.Copy(out, states)
	return out
}

func (n *valuePlan) addAbsent(states map[string]validation.FieldState, prefix string, path validation.Path, budget *int) bool {
	for _, field := range n.fields {
		*budget--
		if *budget < 0 {
			return false
		}
		name := join(prefix, field.name)
		childPath := append(slices.Clip(path), field.wire)
		states[name] = validation.FieldState{Path: childPath, Label: field.label}
		if !field.node.addAbsent(states, name, childPath, budget) {
			return false
		}
	}
	return true
}

func (p *Prepared) workload(n *valuePlan, v reflect.Value, budget *int) bool {
	*budget--
	if *budget < 0 {
		return false
	}
	v = deref(v)
	if !v.IsValid() {
		return true
	}
	if n.optional {
		if !v.Field(dtofields.PresentIndex).Bool() || v.Field(dtofields.NullIndex).Bool() {
			return true
		}
		v = deref(v.Field(dtofields.ValueIndex))
		if !v.IsValid() {
			return true
		}
	}
	if n.elem != nil {
		for i := 0; i < v.Len(); i++ {
			if !p.workload(n.elem, v.Index(i), budget) {
				return false
			}
		}
		return true
	}
	for _, f := range n.fields {
		fv := fieldValue(v, f.index)
		if !ruleWork(f.rules, fv, budget) || !p.workload(f.node, fv, budget) {
			return false
		}
	}
	return true
}
func ruleWork(rules []rule, v reflect.Value, budget *int) bool {
	v = deref(v)
	if v.IsValid() && dtofields.Optional(v.Type()) {
		v = deref(v.Field(dtofields.ValueIndex))
	}
	for _, r := range rules {
		*budget--
		if *budget < 0 {
			return false
		}
		if r.name == "unique" && v.IsValid() {
			if v.Len() > *budget {
				return false
			}
			*budget -= v.Len()
		}
		if r.name == "dive" && v.IsValid() {
			for i := 0; i < v.Len(); i++ {
				if !ruleWork(r.children, v.Index(i), budget) {
					return false
				}
			}
		}
	}
	return true
}
func deref(v reflect.Value) reflect.Value {
	for v.IsValid() && v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return reflect.Value{}
		}
		v = v.Elem()
	}
	return v
}
func fieldValue(v reflect.Value, index []int) reflect.Value {
	for _, i := range index {
		v = deref(v)
		if !v.IsValid() {
			return v
		}
		v = v.Field(i)
	}
	return v
}
func elementKey(key string, i int) string { return key + "[" + strconv.Itoa(i) + "]" }

func join(a, b string) string {
	if a == "" {
		return b
	}
	return a + "." + b
}
func (p *Prepared) states(n *valuePlan, v reflect.Value, key string, path validation.Path, out map[string]validation.FieldState) {
	v = deref(v)
	if !v.IsValid() {
		return
	}
	if n.optional {
		if !v.Field(dtofields.PresentIndex).Bool() || v.Field(dtofields.NullIndex).Bool() {
			return
		}
		v = deref(v.Field(dtofields.ValueIndex))
		if !v.IsValid() {
			return
		}
	}
	if n.elem != nil {
		for i := 0; i < v.Len(); i++ {
			ik := elementKey(key, i)
			ip := append(slices.Clip(path), i)
			null := !deref(v.Index(i)).IsValid()
			out[ik] = validation.FieldState{Path: ip, Present: true, Null: null, Decoded: !null}
			p.states(n.elem, v.Index(i), ik, ip, out)
		}
		return
	}
	for _, f := range n.fields {
		fv := fieldValue(v, f.index)
		name := join(key, f.name)
		fp := append(slices.Clip(path), f.wire)
		s := validation.FieldState{Path: fp, Label: f.label, Present: true, Decoded: fv.IsValid()}
		unwrapped := deref(fv)
		if !unwrapped.IsValid() {
			s.Null = true
			s.Decoded = false
		}
		if f.node.optional && unwrapped.IsValid() {
			s.Present = unwrapped.Field(dtofields.PresentIndex).Bool()
			s.Null = unwrapped.Field(dtofields.NullIndex).Bool()
			s.Decoded = s.Present && !s.Null
		}
		out[name] = s
		p.states(f.node, fv, name, fp, out)
	}
}

// Tag checks read the original states. Only a failed rule needs an
// independent context to resolve aliases and mark invalid ancestors.
type fieldChecks struct {
	states map[string]validation.FieldState
	limit  int
	issues *validation.Context
}

func (f *fieldChecks) collector() *validation.Context {
	if f.issues == nil {
		f.issues = validation.NewContext(f.states, f.limit)
	}
	return f.issues
}

func (p *Prepared) walk(n *valuePlan, v reflect.Value, key string, checks *fieldChecks) {
	v = deref(v)
	if !v.IsValid() {
		return
	}
	if n.optional {
		if !v.Field(dtofields.PresentIndex).Bool() || v.Field(dtofields.NullIndex).Bool() {
			return
		}
		v = deref(v.Field(dtofields.ValueIndex))
		if !v.IsValid() {
			return
		}
	}
	if n.elem != nil {
		for i := 0; i < v.Len(); i++ {
			p.walk(n.elem, v.Index(i), elementKey(key, i), checks)
		}
		return
	}
	for _, f := range n.fields {
		fv := fieldValue(v, f.index)
		name := join(key, f.name)
		s, ok := checks.states[name]
		if !ok {
			continue
		}
		label := f.label
		if s.Label != "" {
			label = s.Label
		}
		if f.node.optional && s.Present && s.Null && !f.nullable && !s.Invalid {
			// Record the rejection and stop here: the remaining rules, including
			// present, must not report the same null a second time.
			checks.collector().Add(name, "required", p.message(name, label, rule{name: "nullable"}, fv))
			s.Invalid = true
		}
		p.apply(f.rules, fv, name, s, label, checks)
		if s.Decoded && !s.Null {
			p.walk(f.node, fv, name, checks)
		}
	}
}
func (p *Prepared) custom(n *valuePlan, v reflect.Value, key string, states map[string]validation.FieldState, c *validation.Context) {
	v = deref(v)
	if !v.IsValid() {
		return
	}
	if n.optional {
		if !v.Field(dtofields.PresentIndex).Bool() || v.Field(dtofields.NullIndex).Bool() {
			return
		}
		v = deref(v.Field(dtofields.ValueIndex))
		if !v.IsValid() {
			return
		}
	}
	// Run checks on valid elements even if a sibling failed conversion.
	// Do not pass a partially decoded slice to its collection validator.
	skipSlice := n.elem != nil && n.validatesSelf && c.Invalid(key)
	if n.elem != nil && n.elem.hasCustom {
		for i := 0; i < v.Len(); i++ {
			ik := elementKey(key, i)
			s, ok := states[ik]
			if ok && s.Decoded && !s.Null {
				p.custom(n.elem, v.Index(i), ik, states, c)
			}
		}
	}
	for _, f := range n.fields {
		if !f.node.hasCustom {
			continue
		}
		name := join(key, f.name)
		s, ok := states[name]
		if ok && s.Decoded && !s.Null {
			p.custom(f.node, fieldValue(v, f.index), name, states, c)
		}
	}
	// A named slice may have a validator of its own after its elements.
	if !n.validatesSelf || skipSlice || !v.CanAddr() {
		return
	}
	validator := v.Addr().Interface().(customValidator)
	if key == "" {
		validator.Validate(c)
		return
	}
	sub := c.Scope(key)
	validator.Validate(sub)
	c.Merge(sub.Err())
}
func (p *Prepared) apply(rules []rule, v reflect.Value, key string, s validation.FieldState, label string, checks *fieldChecks) {
	if s.Invalid {
		return
	}
	original := v
	v = deref(v)
	optional := v.IsValid() && dtofields.Optional(v.Type())
	if optional {
		v = deref(v.Field(dtofields.ValueIndex))
	}
	for _, r := range rules {
		if r.name == "ifpresent" {
			if !s.Present {
				return
			}
			continue
		}
		if r.name == "present" {
			if !s.Present || s.Null {
				checks.collector().Add(key, "required", p.message(key, label, r, v))
			}
			continue
		}
		if s.Invalid {
			return
		}
		if optional && (!s.Present || s.Null) {
			continue
		}
		if r.name == "omitempty" {
			if !v.IsValid() || (v.IsZero() && (original.Kind() != reflect.Pointer || original.IsNil())) || s.Null || !s.Decoded {
				return
			}
			continue
		}
		if r.name == "required" {
			zero := !v.IsValid() || v.IsZero()
			if original.IsValid() && original.Kind() == reflect.Pointer {
				zero = original.IsNil()
			}
			if !v.IsValid() || s.Null || !s.Decoded || zero {
				checks.collector().Add(key, "required", p.message(key, label, r, v))
			}
			continue
		}
		if !s.Decoded || s.Null || !v.IsValid() {
			continue
		}
		if r.name == "unique" {
			p.unique(v, key, label, r, checks)
			continue
		}
		if r.name == "dive" {
			for i := 0; i < v.Len(); i++ {
				item := v.Index(i)
				ik := elementKey(key, i)
				is, ok := checks.states[ik]
				if !ok {
					continue
				}
				p.apply(r.children, item, ik, is, label, checks)
			}
			continue
		}
		valid, err := p.matches(v, r)
		if err != nil {
			checks.collector().Merge(err)
			return
		}
		if !valid {
			checks.collector().Add(key, ruleCode(r.name), p.message(key, label, r, v))
		}
	}
}
func (p *Prepared) matches(v reflect.Value, r rule) (bool, error) {
	switch r.name {
	case "bytesmax":
		return len(deref(v).String()) <= r.limit, nil
	case "utf16max":
		remaining := r.limit
		for _, ch := range deref(v).String() {
			remaining -= utf16.RuneLen(ch)
			if remaining < 0 {
				return false, nil
			}
		}
		return true, nil
	}
	if r.enum != nil {
		_, ok := r.enum[deref(v).Interface()]
		return ok, nil
	}
	return p.evaluate(v.Interface(), r.expression)
}

// Limit keys to concrete scalars with value equality. No floats, pointer
// identity or dynamic interface keys participate in validation.
func uniqueKind(k reflect.Kind) bool {
	return k == reflect.String || k == reflect.Bool || k >= reflect.Int && k <= reflect.Uint64
}

func (p *Prepared) unique(v reflect.Value, key, label string, r rule, checks *fieldChecks) {
	seen := make(map[any]struct{}, v.Len())
	for i := 0; i < v.Len(); i++ {
		element := elementKey(key, i)
		state, known := checks.states[element]
		if known && (!state.Decoded || state.Invalid || state.Null) {
			continue
		}
		value := v.Index(i).Interface()
		if _, exists := seen[value]; exists {
			if !known {
				element = key
			}
			// The error path identifies the duplicate. Keep message overrides
			// on the collection that declares unique, after element overrides.
			msg := p.pathMessage(element, r.name)
			if msg == "" {
				msg = p.message(key, label, r, v)
			}
			checks.collector().Add(element, "unique", msg)
			return
		}
		seen[value] = struct{}{}
	}
}

func ruleCode(name string) string {
	switch name {
	case "gte", "gt", "min":
		return "min"
	case "lte", "lt", "max", "bytesmax", "utf16max":
		return "max"
	case "len":
		return "length"
	case "oneof", "enum":
		return "enum"
	}
	return "format"
}

var arrayIndex = regexp.MustCompile(`\[[0-9]+\]`)

func (p *Prepared) pathMessage(key, rule string) string {
	if len(p.options.Messages) == 0 {
		return ""
	}
	if msg := p.options.Messages[key+"."+rule]; msg != "" {
		return msg
	}
	if strings.Contains(key, "[") {
		key = arrayIndex.ReplaceAllString(key, "[]")
		if msg := p.options.Messages[key+"."+rule]; msg != "" {
			return msg
		}
	}
	return ""
}

func (p *Prepared) override(key, rule string) string {
	if msg := p.pathMessage(key, rule); msg != "" || len(p.fieldMessages) == 0 {
		return msg
	}
	if strings.Contains(key, "[") {
		key = arrayIndex.ReplaceAllString(key, "[]")
	}
	return p.fieldMessages[strings.TrimSuffix(key, "[]")]
}

func (p *Prepared) message(key, label string, r rule, v reflect.Value) string {
	if m := p.override(key, r.name); m != "" {
		return m
	}
	if r.message != "" {
		return r.message
	}
	if p.options.Language == "en" {
		switch r.name {
		case "present":
			return label + " must be provided"
		case "required":
			return label + " is required"
		case "nullable":
			return label + " must not be null"
		case "bytesmax":
			return label + " must be at most " + r.param + " bytes"
		case "utf16max":
			return label + " must be at most " + r.param + " UTF-16 code units"
		case "unique":
			return label + " must contain unique values"
		}
		return label + " must satisfy " + r.name + " " + r.param
	}
	switch r.name {
	case "present":
		return label + "必须传入"
	case "required":
		return label + "不能为空"
	case "nullable":
		return label + "不能为 null"
	case "bytesmax":
		return label + "不能超过 " + r.param + " 个字节"
	case "utf16max":
		return label + "不能超过 " + r.param + " 个 UTF-16 码元"
	case "unique":
		return label + "不能重复"
	case "email":
		return label + "必须是有效邮箱"
	case "uuid":
		return label + "必须是有效 UUID"
	case "oneof", "enum":
		return label + "不在允许范围内"
	}
	unit := ""
	if v.IsValid() {
		switch v.Kind() {
		case reflect.String:
			unit = " 个字符"
		case reflect.Slice:
			unit = " 项"
		}
	}
	switch r.name {
	case "min", "gte":
		return label + "不能小于 " + r.param + unit
	case "max", "lte":
		return label + "不能大于 " + r.param + unit
	case "gt":
		return label + "必须大于 " + r.param + unit
	case "lt":
		return label + "必须小于 " + r.param + unit
	case "len":
		return label + "必须为 " + r.param + unit
	}
	return label + "格式不正确"
}
func fieldName(f reflect.StructField) string {
	if name := strings.Split(f.Tag.Get("json"), ",")[0]; name != "" {
		return name
	}
	r := []rune(f.Name)
	var b strings.Builder
	for i, c := range r {
		if unicode.IsUpper(c) && i > 0 && (unicode.IsLower(r[i-1]) || unicode.IsDigit(r[i-1]) || (i+1 < len(r) && unicode.IsLower(r[i+1]) && !(i+1 == len(r)-1 && r[i+1] == 's'))) {
			b.WriteByte('_')
		}
		b.WriteRune(unicode.ToLower(c))
	}
	return b.String()
}
