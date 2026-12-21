// Package redact applies bounded, instance-local structured logging policies.
package redact

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"reflect"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/maxtanforge/go-frame/internal/errdetail"
	"github.com/maxtanforge/go-frame/telemetry/operation"
)

const hidden = "***"

// Rule matches one normalized key everywhere or a dot-separated group path.
// The zero action hides the complete value. Mask must be concurrency safe.
type Rule struct {
	Path           string
	Drop           bool
	Prefix, Suffix int
	Mask           func(string) string
}

// Policy is an immutable set of compiled redaction rules.
type Policy struct{ rules map[string]Rule }

func key(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(strings.ToLower(s), "_", ""), "-", "")
}
func priority(r Rule) int {
	if r.Drop {
		return 3
	}
	if r.Prefix == 0 && r.Suffix == 0 && r.Mask == nil {
		return 2
	}
	return 1
}

// New validates custom rules and adds mandatory credential protection.
func New(rules ...Rule) (*Policy, error) {
	if len(rules) > 256 {
		return nil, errors.New("redact: too many rules")
	}
	p := &Policy{rules: make(map[string]Rule)}
	for _, r := range rules {
		k := key(r.Path)
		if len(r.Path) > 256 || !utf8.ValidString(k) || r.Prefix < 0 || r.Prefix > 128 || r.Suffix < 0 || r.Suffix > 128 || r.Drop && r.Mask != nil || (r.Mask != nil || r.Drop) && (r.Prefix+r.Suffix > 0) {
			return nil, errors.New("redact: invalid rule")
		}
		for _, part := range strings.Split(k, ".") {
			if part == "" || strings.ContainsFunc(part, func(v rune) bool { return unicode.IsControl(v) || unicode.IsSpace(v) }) {
				return nil, errors.New("redact: invalid path")
			}
		}
		if prior, ok := p.rules[k]; ok {
			if priority(prior) == 1 && priority(r) == 1 {
				return nil, errors.New("redact: conflicting masks")
			}
			if priority(prior) >= priority(r) {
				continue
			}
		}
		p.rules[k] = r
	}
	for k, r := range p.rules {
		if i := strings.LastIndexByte(k, '.'); i >= 0 && priority(r) == 1 {
			if global, ok := p.rules[k[i+1:]]; ok && priority(global) == 1 {
				return nil, errors.New("redact: overlapping masks")
			}
		}
	}
	return p, nil
}

func join(parent, name string) string {
	if name == "" {
		return parent
	}
	if parent == "" {
		return key(name)
	}
	return parent + "." + key(name)
}
func (p *Policy) rule(parent, name string) (Rule, bool) {
	r, ok := p.rules[key(name)]
	if path, found := p.rules[join(parent, name)]; found && (!ok || priority(path) > priority(r)) {
		r, ok = path, true
	}
	if !r.Drop && operation.SensitiveKey(name) {
		return Rule{}, true
	}
	return r, ok
}

func mask(r Rule, v any) (out string) {
	defer func() {
		if recover() != nil {
			out = hidden
		}
	}()
	s, ok := v.(string)
	if !ok || len(s) > 16384 || s == hidden || !utf8.ValidString(s) {
		return hidden
	}
	if r.Mask != nil {
		result := r.Mask(s)
		if result == "" || result == s || !operation.TextValid(result, 512) {
			return hidden
		}
		return result
	}
	if r.Prefix+r.Suffix == 0 {
		return hidden
	}
	chars := []rune(s)
	if len(chars) <= r.Prefix+r.Suffix {
		return hidden
	}
	return string(chars[:r.Prefix]) + hidden + string(chars[len(chars)-r.Suffix:])
}

type budget struct{ left int }

func (p *Policy) value(parent, name string, v any, depth int, b *budget) (any, bool) {
	b.left--
	rule, matched := p.rule(parent, name)
	if matched && rule.Drop {
		return nil, false
	}
	if depth > 12 || b.left < 0 {
		return hidden, true
	}
	if matched {
		return mask(rule, v), true
	}
	if v == nil {
		return nil, true
	}
	path := join(parent, name)
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Map:
		if rv.Type().Key().Kind() != reflect.String || rv.Len() > b.left {
			return hidden, true
		}
		out := make(map[string]any, rv.Len())
		it := rv.MapRange()
		for it.Next() {
			k := it.Key().String()
			if val, ok := p.value(path, k, it.Value().Interface(), depth+1, b); ok {
				out[k] = val
			}
		}
		return out, true
	case reflect.Slice, reflect.Array:
		if rv.Type().Elem().Kind() == reflect.Uint8 || rv.Len() > b.left {
			return hidden, true
		}
		out := make([]any, rv.Len())
		for i := range out {
			out[i], _ = p.value(path, "", rv.Index(i).Interface(), depth+1, b)
		}
		return out, true
	case reflect.String:
		if n, ok := v.(json.Number); ok {
			return n, true
		}
		return rv.String(), true
	case reflect.Bool:
		return rv.Bool(), true
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Int(), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return rv.Uint(), true
	case reflect.Float32, reflect.Float64:
		return rv.Float(), true
	}
	return hidden, true
}

// Event snapshots the monitored business fields and captured input before any sink.
func (p *Policy) Event(e operation.Event) operation.Event {
	if p == nil {
		return e
	}
	b := &budget{4096}
	if e.Fields != nil {
		v, _ := p.value("", "fields", e.Fields, 0, b)
		e.Fields, _ = v.(map[string]any)
	}
	if len(e.Request) > 0 {
		var raw any
		dec := json.NewDecoder(bytes.NewReader(e.Request))
		dec.UseNumber()
		if len(e.Request) > 16<<10 || !json.Valid(e.Request) || dec.Decode(&raw) != nil {
			e.Request = nil
		} else {
			cleaned, ok := p.value("", "", raw, 0, b)
			data, err := json.Marshal(cleaned)
			if !ok || err != nil || len(data) > 16<<10 {
				e.Request = nil
			} else {
				e.Request = data
			}
		}
	}
	for k, ptr := range map[string]*string{"actor_name": &e.ActorName, "actor_id": &e.ActorID, "actor_issuer": &e.ActorIssuer, "resource_id": &e.ResourceID, "description": &e.Description, "path": &e.Path} {
		if *ptr != "" {
			if rule, ok := p.rule("", k); ok {
				if rule.Drop {
					*ptr = ""
				} else {
					*ptr = mask(rule, *ptr)
					limit := 128
					switch k {
					case "actor_issuer":
						limit = 256
					case "description":
						limit = 512
					case "path":
						limit = 2048
					}
					if !operation.TextValid(*ptr, limit) {
						*ptr = hidden
					}
				}
			}
		}
	}
	return e
}

type eventKey struct{}
type protected struct {
	policy *Policy
	event  operation.Event
}

// Event already bounded the tree and normalized containers to these two
// types. Copy them without invoking any user mask a second time.
func snapshotFields(fields map[string]any) map[string]any {
	out := maps.Clone(fields)
	for k, v := range out {
		out[k] = snapshotValue(v)
	}
	return out
}

func snapshotValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		return snapshotFields(x)
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = snapshotValue(item)
		}
		return out
	default:
		return v
	}
}

// ProtectEvent filters a captured event for a custom sink. A matching
// structured logger can reuse that snapshot without invoking masks twice.
func (p *Policy) ProtectEvent(ctx context.Context, e operation.Event) (context.Context, operation.Event) {
	if p == nil {
		return ctx, e
	}
	e = p.Event(e)
	snapshot := e
	snapshot.Fields = snapshotFields(e.Fields)
	snapshot.Request = slices.Clone(e.Request)
	return context.WithValue(ctx, eventKey{}, protected{p, snapshot}), e
}

type handler struct {
	slog.Handler
	safe    protected
	p       *Policy
	path    string
	blocked bool
}

// Wrap filters bound and per-record attributes before any formatting.
func (p *Policy) Wrap(next slog.Handler) slog.Handler {
	if p == nil {
		return next
	}
	return handler{Handler: next, p: p}
}
func (h handler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	if _, ok := h.p.rule(h.path, name); ok {
		h.blocked = true
	}
	h.path = join(h.path, name)
	h.Handler = h.Handler.WithGroup(name)
	return h
}
func (h handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	h.Handler = h.Handler.WithAttrs(h.attrs(attrs, &budget{4096}, 0))
	return h
}
func (h handler) attrs(in []slog.Attr, b *budget, depth int) []slog.Attr {
	if h.blocked || depth > 12 || len(in) > b.left {
		return nil
	}
	out := make([]slog.Attr, 0, len(in))
	for _, a := range in {
		if item, ok := h.attr(a, b, depth); ok {
			out = append(out, item)
		}
	}
	return out
}
func (h handler) attr(a slog.Attr, b *budget, depth int) (slog.Attr, bool) {
	if h.blocked || b.left <= 0 {
		return slog.Attr{}, false
	}
	b.left--
	if r, ok := h.p.rule(h.path, a.Key); ok {
		if r.Drop {
			return slog.Attr{}, false
		}
		if priority(r) == 2 {
			return slog.String(a.Key, hidden), true
		}
		return slog.String(a.Key, mask(r, a.Value.Resolve().Any())), true
	}
	v := a.Value.Resolve()
	switch v.Kind() {
	case slog.KindGroup:
		h.path = join(h.path, a.Key)
		return slog.GroupAttrs(a.Key, h.attrs(v.Group(), b, depth+1)...), true
	case slog.KindAny:
		if err, ok := v.Any().(error); ok {
			return slog.String(a.Key, errdetail.Message(err)), true
		}
		if e, ok := v.Any().(operation.Event); ok {
			if h.safe.policy == h.p && reflect.DeepEqual(h.safe.event, e) {
				return slog.Any(a.Key, e), true
			}
			return slog.Any(a.Key, h.p.Event(e)), true
		}
		clean, ok := h.p.value(h.path, a.Key, v.Any(), depth+1, b)
		return slog.Any(a.Key, clean), ok
	default:
		a.Value = v
		return a, true
	}
}
func (h handler) Handle(ctx context.Context, r slog.Record) error {
	h.safe, _ = ctx.Value(eventKey{}).(protected)
	out := slog.NewRecord(r.Time, r.Level, r.Message, r.PC)
	b := &budget{4096}
	r.Attrs(func(a slog.Attr) bool {
		if val, ok := h.attr(a, b, 0); ok {
			out.AddAttrs(val)
		}
		return b.left > 0
	})
	return h.Handler.Handle(ctx, out)
}
