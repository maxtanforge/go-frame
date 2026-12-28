package request

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"mime"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/maxtanforge/go-frame/http/httperror"
	"github.com/maxtanforge/go-frame/id"
	"github.com/maxtanforge/go-frame/internal/dtofields"
	"github.com/maxtanforge/go-frame/internal/timeinput"
	"github.com/maxtanforge/go-frame/pagination"
	"github.com/maxtanforge/go-frame/validation"
)

func inputFailure(status int) error {
	return &httperror.Error{Status: status, Message: "请求参数不正确"}
}
func setText(v reflect.Value, s string) bool {
	if v.Kind() == reflect.Pointer {
		n := reflect.New(v.Type().Elem())
		if !setText(n.Elem(), s) {
			return false
		}
		v.Set(n)
		return true
	}
	if v.Type() == preparedTime {
		at, ok := timeinput.Parse(s, "", time.UTC)
		if !ok {
			return false
		}
		v.Set(reflect.ValueOf(at))
		return true
	}
	if v.Type() == reflect.TypeFor[id.ID]() {
		n, err := id.Parse(s)
		if err != nil {
			return false
		}
		v.SetInt(n.Int64())
		return true
	}
	switch v.Kind() {
	case reflect.String:
		v.SetString(s)
		return true
	case reflect.Bool:
		if s != "true" && s != "false" {
			return false
		}
		v.SetBool(s == "true")
		return true
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if strings.HasPrefix(s, "+") {
			return false
		}
		n, e := strconv.ParseInt(s, 10, v.Type().Bits())
		if e != nil {
			return false
		}
		v.SetInt(n)
		return true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if strings.HasPrefix(s, "+") {
			return false
		}
		n, e := strconv.ParseUint(s, 10, v.Type().Bits())
		if e != nil {
			return false
		}
		v.SetUint(n)
		return true
	case reflect.Float32, reflect.Float64:
		n, e := strconv.ParseFloat(s, v.Type().Bits())
		if e != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			return false
		}
		v.SetFloat(n)
		return true
	}
	return false
}

// Decode binds a fresh DTO and returns per-field presence even when conversion fails.
// Syntax, media-type and resource failures terminate without partial diagnostics.
func (p *Prepared[T]) Decode(w http.ResponseWriter, r *http.Request, params map[string]string) (T, map[string]validation.FieldState, error) {
	var out T
	states, err := p.DecodeInto(w, r, params, &out)
	return out, states, err
}

// DecodeInto binds into a pointer to the compiled type. Use a fresh value
// for each request. A split path and query can populate the same DTO.
func (p *Schema) DecodeInto(w http.ResponseWriter, r *http.Request, params map[string]string, out any) (map[string]validation.FieldState, error) {
	v := reflect.ValueOf(out)
	if v.Kind() != reflect.Pointer || v.IsNil() || v.Elem().Type() != p.typ {
		return nil, ErrSchema
	}
	states := map[string]validation.FieldState{}
	if e := r.Context().Err(); e != nil {
		return states, e
	}
	var data map[string]any
	if p.options.Source == JSON {
		media, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if e != nil || (media != "application/json" && !(strings.HasPrefix(media, "application/") && strings.HasSuffix(media, "+json"))) {
			return states, inputFailure(415)
		}
		if r.Body == nil {
			return states, inputFailure(400)
		}
		raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, p.options.MaxBytes))
		if e != nil {
			if r.Context().Err() != nil {
				return states, r.Context().Err()
			}
			var large *http.MaxBytesError
			if errors.As(e, &large) {
				return states, inputFailure(413)
			}
			return states, inputFailure(400)
		}
		if !utf8.Valid(raw) {
			return states, inputFailure(400)
		}
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		node, e := readPreparedJSON(dec, 0, p.options)
		if e != nil {
			return states, e
		}
		if _, e = dec.Token(); !errors.Is(e, io.EOF) {
			return states, inputFailure(400)
		}
		var ok bool
		data, ok = node.(map[string]any)
		if !ok {
			return states, inputFailure(400)
		}
	} else {
		data = map[string]any{}
		var values url.Values
		if p.options.Source == Form {
			var e error
			values, e = readForm(w, r, p.options.MaxBytes)
			if e != nil {
				return states, e
			}
		} else if p.options.Source == Query {
			if int64(len(r.URL.RawQuery)) > p.options.MaxBytes {
				return states, inputFailure(413)
			}
			var e error
			values, e = url.ParseQuery(r.URL.RawQuery)
			if e != nil {
				return states, inputFailure(400)
			}
		} else {
			values = url.Values{}
			var size int64
			for k, v := range params {
				size += int64(len(k) + len(v))
				if size > p.options.MaxBytes {
					return states, inputFailure(413)
				}
				values[k] = []string{v}
			}
		}
		if len(values) > p.options.MaxFields {
			return states, inputFailure(413)
		}
		for k, v := range values {
			if len(v) > p.options.MaxItems {
				return states, inputFailure(413)
			}
			if !utf8.ValidString(k) {
				return states, inputFailure(400)
			}
			for _, text := range v {
				if !utf8.ValidString(text) {
					return states, inputFailure(400)
				}
			}
			data[k] = v
		}
	}
	issues := []validation.Issue{}
	bindPreparedObject(v.Elem(), p.fields, data, "", nil, states, &issues, p.options)
	if e := r.Context().Err(); e != nil {
		return states, e
	}
	if len(issues) > 0 {
		// Nested unknown keys can precede later field errors. Pagination
		// checks can also append range issues after conversion errors.
		strictJSON := p.options.Source == JSON && p.options.RejectUnknown
		if len(issues) > 1 && (strictJSON || hasPagination(p.fields)) {
			issues = p.OrderIssues(issues)
		}
		return states, validation.NewErrors(issues...)
	}
	return states, nil
}

// Validate declared fragments with the same structural checks as input.
func validJSONDefault(text string, o Options, depth int) bool {
	if int64(len(text)) > o.MaxBytes || !utf8.ValidString(text) {
		return false
	}
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	v, err := readPreparedJSON(dec, depth, o)
	if err != nil || v == nil {
		return false
	}
	if _, err = dec.Token(); !errors.Is(err, io.EOF) {
		return false
	}
	return true
}

func readPreparedJSON(dec *json.Decoder, depth int, o Options) (any, error) {
	// Per-container limits alone allow a product of all nested fan-outs.
	remaining := 16384
	return readJSONNode(dec, depth, o, &remaining)
}
func readJSONNode(dec *json.Decoder, depth int, o Options, remaining *int) (any, error) {
	if *remaining <= 0 {
		return nil, inputFailure(413)
	}
	*remaining--
	tok, e := dec.Token()
	if e != nil {
		return nil, inputFailure(400)
	}
	d, ok := tok.(json.Delim)
	if !ok {
		return tok, nil
	}
	if depth >= o.MaxDepth {
		return nil, inputFailure(413)
	}
	if d == '{' {
		obj := map[string]any{}
		for dec.More() {
			k, e := dec.Token()
			if e != nil {
				return nil, inputFailure(400)
			}
			key, ok := k.(string)
			if !ok {
				return nil, inputFailure(400)
			}
			if _, exists := obj[key]; exists {
				return nil, inputFailure(400)
			}
			if len(obj) >= o.MaxFields {
				return nil, inputFailure(413)
			}
			v, e := readJSONNode(dec, depth+1, o, remaining)
			if e != nil {
				return nil, e
			}
			obj[key] = v
		}
		end, e := dec.Token()
		if e != nil || end != json.Delim('}') {
			return nil, inputFailure(400)
		}
		return obj, nil
	}
	if d == '[' {
		arr := []any{}
		for dec.More() {
			if len(arr) >= o.MaxItems {
				return nil, inputFailure(413)
			}
			v, e := readJSONNode(dec, depth+1, o, remaining)
			if e != nil {
				return nil, e
			}
			arr = append(arr, v)
		}
		end, e := dec.Token()
		if e != nil || end != json.Delim(']') {
			return nil, inputFailure(400)
		}
		return arr, nil
	}
	return nil, inputFailure(400)
}
func joinGo(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "." + name
}
func bindPreparedObject(v reflect.Value, fs []Field, data map[string]any, prefix string, path validation.Path, states map[string]validation.FieldState, issues *[]validation.Issue, options Options) {
	source := options.Source
	matched := 0
	var current, size *Field
	for i, f := range fs {
		if f.pageCurrent {
			current = &fs[i]
		}
		if f.pageSize {
			size = &fs[i]
		}
		name := f.Path[0].(string)
		raw, present := data[name]
		if present {
			matched++
		}
		gp := joinGo(prefix, f.GoPath)
		fp := append(slices.Clip(path), name)
		state := validation.FieldState{Path: fp, Label: f.Label, Present: present}
		field := v.FieldByIndex(f.Index)
		if present && (f.Input != "" || f.rule.Text != nil || f.rule.First) {
			normalized, omit, ok := f.normalize(raw, options.MaxBytes)
			if !ok {
				state.Invalid = true
				state.Null = raw == nil
				states[gp] = state
				*issues = append(*issues, validation.Issue{Path: fp, Code: "type", Message: f.Label + "格式不正确"})
				continue
			}
			if omit {
				state.Omitted = true
				state.RawNull = raw == nil
				state.Present = false
				present = false
			}
			raw = normalized
		}
		if !present {
			if f.HasDefault {
				state.Decoded = f.setText(field, f.Default)
			}
			if source == Path {
				state.Invalid = true
				*issues = append(*issues, validation.Issue{Path: fp, Code: "required", Message: f.Label + "不能为空"})
			}
			states[gp] = state
			continue
		}
		state.Null = raw == nil
		if f.Optional {
			field.Field(dtofields.PresentIndex).SetBool(true)
			field.Field(dtofields.NullIndex).SetBool(state.Null)
			field = field.Field(dtofields.ValueIndex)
		}
		var valid bool
		if raw == nil {
			valid = (f.Optional && f.Nullable) || (!f.Optional && field.Kind() == reflect.Pointer)
		} else {
			valid = bindPreparedValue(field, raw, f, gp, fp, states, issues, options)
		}
		state.Decoded = valid && !state.Null
		state.Invalid = !valid
		states[gp] = state
		if !valid {
			*issues = append(*issues, validation.Issue{Path: fp, Code: "type", Message: f.Label + "格式不正确"})
		}
	}
	if matched != len(data) && (options.RejectUnknown || source == Path) {
		*issues = append(*issues, validation.Issue{Code: "validation", Message: "请求包含未知参数"})
	}
	if current != nil && size != nil {
		bindPagination(v, current, size, prefix, states, issues, options.Pagination)
	}
}

func bindPagination(v reflect.Value, current, size *Field, prefix string, states map[string]validation.FieldState, issues *[]validation.Issue, p pagination.Policy) {
	currentKey, sizeKey := joinGo(prefix, current.GoPath), joinGo(prefix, size.GoPath)
	dst := v.FieldByIndex(size.Index[:len(size.Index)-1]).Addr().Interface().(*pagination.Input)
	reject := func(key, code, message string) {
		state := states[key]
		state.Invalid = true
		states[key] = state
		*issues = append(*issues, validation.Issue{Path: state.Path, Code: code, Message: state.Label + message})
	}
	if !states[currentKey].Invalid && dst.Current < 1 {
		reject(currentKey, "min", "不能小于 1")
	}
	if !states[sizeKey].Invalid {
		if dst.Size < 1 {
			reject(sizeKey, "min", "不能小于 1")
		} else if dst.Size > p.MaxSize {
			reject(sizeKey, "max", "不能大于 "+strconv.FormatInt(p.MaxSize, 10))
		}
	}
	if states[currentKey].Invalid || states[sizeKey].Invalid {
		return
	}
	in, err := p.Bind(dst.Current, dst.Size)
	if err != nil {
		reject(currentKey, "offset", "超出分页偏移范围")
		return
	}
	*dst = in
}

func bindPreparedValue(v reflect.Value, raw any, f Field, gp string, path validation.Path, states map[string]validation.FieldState, issues *[]validation.Issue, options Options) bool {
	source := options.Source
	if v.Kind() == reflect.Pointer {
		n := reflect.New(v.Type().Elem())
		ok := bindPreparedValue(n.Elem(), raw, f, gp, path, states, issues, options)
		if ok {
			v.Set(n)
		}
		return ok
	}
	if source != JSON {
		ss := raw.([]string)
		if v.Kind() != reflect.Slice {
			return len(ss) == 1 && f.setText(v, ss[0])
		}
		v.Set(reflect.MakeSlice(v.Type(), len(ss), len(ss)))
		for i, s := range ss {
			ip := append(slices.Clip(path), i)
			key := gp + "[" + strconv.Itoa(i) + "]"
			ok := setText(v.Index(i), s)
			states[key] = validation.FieldState{Path: ip, Label: f.Label, Present: true, Decoded: ok, Invalid: !ok}
			if !ok {
				*issues = append(*issues, validation.Issue{Path: ip, Code: "type", Message: f.Label + "格式不正确"})
			}
		}
		return true
	}
	if f.policy.Text {
		s, ok := raw.(string)
		return ok && f.setText(v, s)
	}
	if v.Kind() == reflect.Struct && v.Type() != preparedTime {
		obj, ok := raw.(map[string]any)
		if !ok {
			return false
		}
		bindPreparedObject(v, f.Children, obj, gp, path, states, issues, options)
		return true
	}
	if v.Kind() == reflect.Slice {
		arr, ok := raw.([]any)
		if !ok {
			return false
		}
		v.Set(reflect.MakeSlice(v.Type(), len(arr), len(arr)))
		for i, item := range arr {
			ip := append(slices.Clip(path), i)
			key := gp + "[" + strconv.Itoa(i) + "]"
			valid := false
			if item == nil {
				valid = v.Index(i).Kind() == reflect.Pointer
			} else {
				if f.policy.Accept != "" {
					// Slice policies cannot drop items or change their indices.
					item, _, _ = f.policy.normalize(item)
				}
				valid = bindPreparedValue(v.Index(i), item, f, key, ip, states, issues, options)
			}
			states[key] = validation.FieldState{Path: ip, Label: f.Label, Present: true, Null: item == nil, Decoded: valid && item != nil, Invalid: !valid}
			if !valid {
				*issues = append(*issues, validation.Issue{Path: ip, Code: "type", Message: f.Label + "格式不正确"})
			}
		}
		return true
	}
	if f.policy.Layout != "" {
		if millis, ok := raw.(json.Number); ok && f.policy.Accept == "millis" {
			ms, err := millis.Int64()
			if err != nil {
				return false
			}
			at := time.UnixMilli(ms).In(f.policy.location)
			if at.Year() < 1 || at.Year() > 9999 {
				return false
			}
			if f.policy.Layout == time.DateOnly {
				at = time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, f.policy.location)
			}
			v.Set(reflect.ValueOf(at))
			return true
		}
		s, ok := raw.(string)
		return ok && f.setText(v, s)
	}
	if v.Type() == reflect.TypeFor[id.ID]() {
		s, ok := raw.(string)
		return ok && setText(v, s)
	}
	if f.StringEncoded {
		s, ok := raw.(string)
		if !ok {
			return false
		}
		if v.Kind() == reflect.String {
			var unquoted string
			if json.Unmarshal([]byte(s), &unquoted) != nil {
				return false
			}
			v.SetString(unquoted)
			return true
		}
		return setText(v, s)
	}
	switch val := raw.(type) {
	case string:
		if f.policy.Accept == "string" {
			return decimalText.MatchString(val) && setText(v, val)
		}
		if v.Kind() != reflect.String {
			return false
		}
		v.SetString(val)
		return true
	case bool:
		if v.Kind() != reflect.Bool {
			return false
		}
		v.SetBool(val)
		return true
	case json.Number:
		if v.Kind() == reflect.String || v.Kind() == reflect.Bool {
			return false
		}
		return setText(v, string(val))
	}
	return false
}
