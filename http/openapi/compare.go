package openapi

import (
	"bytes"
	"cmp"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"reflect"
	"slices"
	"strings"
)

// ChangeKind describes a review finding for an exported contract.
type ChangeKind string

// Findings summarize common changes. Review also covers unsupported constructs.
const (
	OperationRemoved     ChangeKind = "operation_removed"
	AccessChanged        ChangeKind = "access_changed"
	InputRequired        ChangeKind = "input_required"
	EnumNarrowed         ChangeKind = "enum_narrowed"
	NullRejected         ChangeKind = "null_rejected"
	ResponseFieldRemoved ChangeKind = "response_field_removed"
	ResponseOpened       ChangeKind = "response_opened"
	TypeChanged          ChangeKind = "type_changed"
	Review               ChangeKind = "review"
)

// Change identifies an operation and a logical field path without copying
// default values, examples, enum literals or other input data.
type Change struct {
	Kind      ChangeKind `json:"kind"`
	Operation string     `json:"operation,omitempty"`
	Field     string     `json:"field,omitempty"`
}

type node = map[string]any

func readContract(raw []byte) (node, error) {
	if !jsontext.Value(raw).IsValid() {
		return nil, errors.New("openapi: invalid JSON")
	}
	var doc node
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	info := child(doc, "info")
	if strings.TrimSpace(textOf(info["version"])) == "" {
		return nil, errors.New("openapi: missing info.version")
	}
	delete(info, "version")
	return doc, nil
}

func child(n node, key string) node { v, _ := n[key].(node); return v }
func list(n node, key string) []any { v, _ := n[key].([]any); return v }
func textOf(v any) string           { s, _ := v.(string); return s }

// Compare summarizes differences between two go-frame OpenAPI exports. Only
// info.version, formatting and key order are ignored. An empty result means
// equality, not a proof of compatibility for arbitrary OpenAPI documents.
func Compare(previous, current []byte) ([]Change, error) {
	oldDoc, err := readContract(previous)
	if err != nil {
		return nil, err
	}
	newDoc, err := readContract(current)
	if err != nil {
		return nil, err
	}
	changes := make([]Change, 0)
	if reflect.DeepEqual(oldDoc, newDoc) {
		return changes, nil
	}
	oldPaths, newPaths := child(oldDoc, "paths"), child(newDoc, "paths")
	for route, entry := range oldPaths {
		methods, _ := entry.(node)
		for method, raw := range methods {
			before, _ := raw.(node)
			after := child(child(newPaths, route), method)
			op := strings.ToUpper(method) + " " + route
			if before == nil || reflect.DeepEqual(before, after) {
				continue
			}
			if after == nil {
				changes = append(changes, Change{Kind: OperationRemoved, Operation: op})
				continue
			}
			diff := operationDiff{op: op}
			diff.compare(before, after)
			if len(diff.changes) == 0 {
				diff.add(Review, "")
			}
			changes = append(changes, diff.changes...)
		}
	}
	for route, entry := range newPaths {
		methods, _ := entry.(node)
		for method := range methods {
			if child(child(oldPaths, route), method) == nil {
				changes = append(changes, Change{Kind: Review, Operation: strings.ToUpper(method) + " " + route})
			}
		}
	}
	delete(oldDoc, "paths")
	delete(newDoc, "paths")
	if len(changes) == 0 || !reflect.DeepEqual(oldDoc, newDoc) {
		changes = append(changes, Change{Kind: Review})
	}
	slices.SortFunc(changes, func(a, b Change) int {
		return cmp.Or(cmp.Compare(a.Operation, b.Operation), cmp.Compare(a.Field, b.Field), cmp.Compare(a.Kind, b.Kind))
	})
	return slices.Compact(changes), nil
}

type operationDiff struct {
	op      string
	changes []Change
}

func (d *operationDiff) add(kind ChangeKind, field string) {
	d.changes = append(d.changes, Change{kind, d.op, field})
}

func params(op node) map[string]node {
	out := map[string]node{}
	for _, raw := range list(op, "parameters") {
		p, _ := raw.(node)
		out[textOf(p["in"])+"."+textOf(p["name"])] = p
	}
	return out
}
func (d *operationDiff) compare(a, b node) {
	if !reflect.DeepEqual(a["security"], b["security"]) || !reflect.DeepEqual(a["x-access"], b["x-access"]) {
		d.add(AccessChanged, "")
	}
	old := params(a)
	for name, p := range params(b) {
		if old[name]["required"] != true && p["required"] == true {
			d.add(InputRequired, name)
		}
		d.schema(child(old[name], "schema"), child(p, "schema"), name, false, 0)
	}
	prev, next := child(a, "requestBody"), child(b, "requestBody")
	if prev["required"] != true && next["required"] == true {
		d.add(InputRequired, "body")
	}
	d.content(prev, next, "body", false)
	for code := range child(a, "responses") {
		next := child(child(b, "responses"), code)
		if next == nil {
			d.add(Review, "response."+code)
			continue
		}
		d.content(child(child(a, "responses"), code), next, "response."+code, true)
	}
}
func (d *operationDiff) content(a, b node, path string, output bool) {
	for media := range child(a, "content") {
		old := child(child(child(a, "content"), media), "schema")
		next := child(child(child(b, "content"), media), "schema")
		d.schema(old, next, path, output, 0)
	}
}

// Generated nullable schemas and alternate wire spellings use anyOf.
// The first branch represents the declared type.
func primary(n node) (node, bool) {
	nullable := false
	for range 16 {
		choices := list(n, "anyOf")
		if len(choices) == 0 {
			break
		}
		for _, raw := range choices {
			item, _ := raw.(node)
			if item["type"] == "null" {
				nullable = true
			}
		}
		n, _ = choices[0].(node)
	}
	return n, nullable
}

func (d *operationDiff) schema(a, b node, path string, output bool, depth int) {
	if a == nil || b == nil || reflect.DeepEqual(a, b) {
		return
	}
	if depth >= 32 {
		d.add(Review, path)
		return
	}
	a, oldNull := primary(a)
	b, newNull := primary(b)
	if oldNull && !newNull {
		d.add(NullRejected, path)
	}
	if output && len(a) > 0 && (len(b) == 0 || b["additionalProperties"] != nil && a["additionalProperties"] == nil) {
		d.add(ResponseOpened, path)
		return
	}
	if textOf(a["type"]) != textOf(b["type"]) {
		d.add(TypeChanged, path)
		return
	}
	oldValues, newValues := list(a, "enum"), list(b, "enum")
	if restrictsEnum(oldValues, newValues) {
		d.add(EnumNarrowed, path)
	}
	// A client may exhaustively switch on the previously published response
	// values. Report widening even if another field also changed.
	if output && restrictsEnum(newValues, oldValues) {
		d.add(ResponseOpened, path)
	}
	if !output {
		known := map[string]bool{}
		for _, key := range list(a, "required") {
			known[textOf(key)] = true
		}
		for _, key := range list(b, "required") {
			if name := textOf(key); name != "" && !known[name] {
				d.add(InputRequired, path+"."+name)
			}
		}
	}
	old, newFields := child(a, "properties"), child(b, "properties")
	for name := range old {
		if output && child(newFields, name) == nil {
			d.add(ResponseFieldRemoved, path+"."+name)
			continue
		}
		d.schema(child(old, name), child(newFields, name), path+"."+name, output, depth+1)
	}
	d.schema(child(a, "items"), child(b, "items"), path+"[]", output, depth+1)
}

func restrictsEnum(previous, current []any) bool {
	if len(current) == 0 {
		return false
	}
	if len(previous) == 0 {
		return true
	}
	allowed := make(map[any]bool, len(current))
	for _, v := range current {
		if reflect.TypeOf(v) == nil || reflect.TypeOf(v).Comparable() {
			allowed[v] = true
		}
	}
	return slices.ContainsFunc(previous, func(v any) bool {
		return reflect.TypeOf(v) != nil && !reflect.TypeOf(v).Comparable() || !allowed[v]
	})
}
