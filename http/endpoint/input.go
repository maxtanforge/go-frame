package endpoint

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/maxtanforge/go-frame/http/binding"
	"github.com/maxtanforge/go-frame/http/request"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/pagination"
	"github.com/maxtanforge/go-frame/validation"
	"github.com/maxtanforge/go-frame/validation/tags"
)

type decoder struct {
	typ        reflect.Type
	path, main *request.Schema
	body       bool
	rules      *tags.Prepared
	keys       []string
}

func addParams(c *router.Contract, source request.Source, prefix string, fields []request.Field) {
	for _, f := range fields {
		name := prefix + f.Path[0].(string)
		param := router.Parameter{
			WireType: f.WireType(), Source: string(source), Name: name, Label: f.Label, Type: f.Type.String(),
			Rules: f.Rules, Input: f.Input, Optional: f.Optional, StringEncoded: f.StringEncoded,
			Default: f.Default, HasDefault: f.HasDefault,
		}
		pointerNull := f.Type.Kind() == reflect.Pointer && !strings.Contains(f.Input, "null=")
		if pointerNull && param.HasDefault {
			explicit := param
			explicit.HasDefault = false
			pointerNull = !explicit.Required()
		}
		param.Nullable = source == request.JSON && !param.Required() && (f.Nullable || pointerNull || strings.Contains(f.Input, "null=omit"))
		c.Parameters = append(c.Parameters, param)
		if len(f.Children) > 0 {
			addParams(c, source, name+".", f.Children)
		}
	}
}

// Infer a single source before preparing the decoder. Untagged anonymous
// structs are flattened by request, so their explicit sources count too.
func inputSource(t reflect.Type, embedded, queryDefault bool, seen map[reflect.Type]bool, source *request.Source) error {
	if seen[t] {
		return nil
	}
	seen[t] = true
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		// An embedded pagination.Input inherits the endpoint's source even
		// though it supplies JSON field names.
		flatten := f.Anonymous && f.Type.Kind() == reflect.Struct && f.Tag.Get("json") == "" && f.Tag.Get("query") == "" && f.Tag.Get("form") == ""
		if isMeta(f) || flatten && f.Type == reflect.TypeFor[pagination.Input]() {
			continue
		}
		if _, ok := f.Tag.Lookup("path"); ok {
			if embedded {
				return errors.New("endpoint: declare path fields directly on the request")
			}
			continue
		}
		if flatten {
			if err := inputSource(f.Type, true, queryDefault, seen, source); err != nil {
				return err
			}
			continue
		}
		for _, kind := range []request.Source{request.Query, request.Form, request.JSON} {
			tag, ok := f.Tag.Lookup(string(kind))
			if !ok || tag == "-" {
				continue
			}
			if kind == request.JSON && (queryDefault || f.Tag.Get("query") != "" || f.Tag.Get("form") != "") {
				continue
			}
			if *source != "" && *source != kind {
				return errors.New("endpoint: conflicting request sources")
			}
			*source = kind
		}
	}
	return nil
}

func prepare(t reflect.Type, r *router.Route, o binding.Options, upload *multipartPolicy) (*decoder, error) {
	d := &decoder{typ: t}
	var err error
	hasPath := false
	other := 0
	var source request.Source
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if isMeta(f) {
			continue
		}
		if name, ok := f.Tag.Lookup("path"); ok {
			if name == "" || f.Tag.Get("query") != "" || f.Tag.Get("json") != "" || f.Tag.Get("form") != "" {
				return nil, fmt.Errorf("%s: conflicting path declaration", f.Name)
			}
			hasPath = true
			continue
		}
		other++
	}
	if err := inputSource(t, false, r.Method == "GET" || r.Method == "HEAD", map[reflect.Type]bool{}, &source); err != nil {
		return nil, err
	}
	if upload != nil {
		if r.Method == "GET" || r.Method == "HEAD" || source != "" && source != request.Form {
			return nil, errors.New("endpoint: multipart requires form fields and a body method")
		}
		source = request.Form
	}
	opts := o.Limits
	if hasPath {
		opts.Source = request.Path
		d.path, err = request.PrepareType(t, opts, true)
		if err != nil {
			return nil, err
		}
		fields := d.path.Fields()
		addParams(r.Contract, request.Path, "", fields)
		for _, f := range fields {
			key := f.Path[0].(string)
			if !strings.Contains(r.Path, "{"+key+"}") && !strings.Contains(r.Path, "{"+key+":") {
				return nil, fmt.Errorf("path parameter %q not in route", key)
			}
			d.keys = append(d.keys, key)
		}
	}
	if len(d.keys) != strings.Count(r.Path, "{") || strings.Contains(r.Path, "*") {
		return nil, errors.New("endpoint: path parameters must match DTO")
	}
	if upload != nil || other > 0 || !hasPath || r.Method == "GET" || r.Method == "HEAD" {
		mainType := t
		if upload == nil && hasPath && other > 0 {
			field, body := t.FieldByName("Body")
			if body && len(field.Index) == 1 && field.Type.Kind() == reflect.Struct && field.Tag.Get("json") == "" && field.Tag.Get("query") == "" && field.Tag.Get("form") == "" {
				if other != 1 {
					return nil, errors.New("endpoint: Body must be the only non-path field")
				}
				d.body = true
				mainType = field.Type
				source = request.JSON
			} else if source == request.JSON || source == "" && r.Method != "GET" && r.Method != "HEAD" {
				return nil, errors.New("endpoint: use Body for JSON with path parameters")
			}
		}
		if source == "" {
			source = request.Query
			if other > 0 && r.Method != "GET" && r.Method != "HEAD" {
				source = request.JSON
			}
		}
		if source == request.JSON || source == request.Form {
			r.Contract.BodySource = string(source)
			r.Contract.IgnoreUnknown = !opts.RejectUnknown
		}
		opts.Source = source
		d.main, err = request.PrepareType(mainType, opts, hasPath && !d.body)
		if err != nil {
			return nil, err
		}
		if p, ok := d.main.Pagination(); ok {
			r.Contract.Pagination = &p
		}
		fields := d.main.Fields()
		for _, f := range fields {
			for _, key := range d.keys {
				if f.Path[0] == key {
					return nil, errors.New("endpoint: duplicate path and input name")
				}
			}
		}
		addParams(r.Contract, source, "", fields)
		if upload != nil {
			r.Contract.BodySource = "multipart"
			for _, name := range upload.limits.FileFields {
				for _, param := range r.Contract.Parameters {
					if param.Name == name {
						return nil, fmt.Errorf("endpoint: duplicate file parameter %q", name)
					}
				}
				count := upload.limits.FileLimits[name]
				r.Contract.Parameters = append(r.Contract.Parameters, router.Parameter{
					Name: name, Source: "file", Type: "binary", Optional: count.Min == 0,
					MinFiles: count.Min, MaxFiles: count.Max,
					Multiple: upload.limits.MaxFiles != 1 && count.Max != 1,
				})
			}
		}
	}
	if o.Validation.MaxDepth == 0 {
		o.Validation.MaxDepth = o.Limits.MaxDepth
	}
	if o.Validation.MaxFields == 0 {
		o.Validation.MaxFields = o.Limits.MaxFields
	}
	if d.main != nil {
		prefix := ""
		if d.body {
			prefix = "Body"
		}
		o.Validation.DefaultInputs = d.main.DefaultInputs(prefix)
	}
	d.rules, err = tags.Prepare(t, o.Validation)
	return d, err
}

func (d *decoder) decode(w http.ResponseWriter, r *http.Request, form url.Values) (any, error) {
	out := reflect.New(d.typ)
	var states map[string]validation.FieldState
	var pathIssues *validation.Errors
	if d.path != nil {
		params := map[string]string{}
		for _, key := range d.keys {
			if value := chi.URLParam(r, key); value != "" {
				params[key] = value
			}
		}
		fields, err := d.path.DecodeInto(w, r, params, out.Interface())
		if err != nil {
			var ok bool
			pathIssues, ok = err.(*validation.Errors) //nolint:errorlint // Collect direct decoder issues only.
			if !ok || errors.Is(err, validation.ErrSchema) {
				return nil, err
			}
			pathIssues = validation.NewErrors(d.rules.BindingIssues(pathIssues, fields)...)
			if d.main == nil {
				return nil, pathIssues
			}
		}
		states = fields
	}
	schema := d.path
	var bindErr error
	if d.main != nil {
		schema = d.main
		target := out
		if d.body {
			target = out.Elem().FieldByName("Body").Addr()
		}
		var fields map[string]validation.FieldState
		if form != nil {
			fields, bindErr = schema.DecodeFormValuesInto(form, target.Interface())
		} else {
			fields, bindErr = schema.DecodeInto(w, r, nil, target.Interface())
		}
		if d.body {
			states["Body"] = validation.FieldState{Path: validation.Path{"body"}, Present: true, Decoded: true, Label: "body"}
			for k, v := range fields {
				states["Body."+k] = v
			}
		} else if states == nil {
			states = fields
		} else {
			maps.Copy(states, fields)
		}
	}
	err := binding.ValidateDecoded(r.Context(), out.Interface(), states, bindErr, schema, d.rules)
	if d.path != nil && d.main != nil && (pathIssues != nil || err != nil) {
		err = d.orderIssues(pathIssues, err)
	}
	if err != nil {
		return nil, err
	}
	return out.Interface(), nil
}

// Only a direct issue collection is safe to merge. Hard errors and wrapped
// diagnostics retain their original status and disclosure policy.
func (d *decoder) orderIssues(pathIssues *validation.Errors, err error) error {
	all, ok := err.(*validation.Errors) //nolint:errorlint // Never promote a wrapped cause to a public issue.
	if err != nil && (!ok || errors.Is(err, validation.ErrSchema)) {
		return err
	}
	paths := pathIssues.Issues()
	other := all.Issues()
	// Source names are disjoint by construction. Keep the main schema's
	// field, array and custom issue ordering intact.
	other = slices.DeleteFunc(other, func(issue validation.Issue) bool {
		if len(issue.Path) == 0 {
			return false
		}
		name, _ := issue.Path[0].(string)
		if !slices.Contains(d.keys, name) {
			return false
		}
		paths = append(paths, issue)
		return true
	})
	if len(paths) == 0 {
		return err
	}
	return validation.NewErrors(append(d.path.OrderIssues(paths), other...)...)
}
