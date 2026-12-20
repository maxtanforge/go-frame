// Package openapi generates opt-in OpenAPI 3.1 documents from compiled routes.
package openapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/internal/isnil"
)

// Catalog is implemented by router.Declared and router.Authenticated.
type Catalog interface {
	Describe(...string) ([]router.Description, error)
	Policies() []router.RoutePolicy
}

// Options selects the document identity and the operations allowed to appear.
type Options struct {
	// FileMediaTypes maps selected file operations to known response media types.
	// Unspecified file types use a wildcard.
	FileMediaTypes map[string]string
	Title, Version string
	OperationIDs   []string
}

type object map[string]any

// Generate returns one JSON document. Invalid selections fail atomically.
// It never registers a documentation endpoint.
func Generate(api Catalog, o Options) ([]byte, error) {
	if isnil.Check(api) || strings.TrimSpace(o.Title) == "" || strings.TrimSpace(o.Version) == "" || len(o.OperationIDs) == 0 {
		return nil, errors.New("openapi: catalog, title, version and operation IDs required")
	}
	ds, err := api.Describe(o.OperationIDs...)
	if err != nil {
		return nil, err
	}
	if len(ds) != len(o.OperationIDs) {
		return nil, errors.New("openapi: incomplete selection")
	}
	contracts := map[string]*router.Contract{}
	for _, p := range api.Policies() {
		if p.Contract != nil {
			contracts[p.Contract.OperationID] = p.Contract
		}
	}
	for id, media := range o.FileMediaTypes {
		parsed, params, e := mime.ParseMediaType(media)
		contract := contracts[id]
		if e != nil || len(params) != 0 || parsed != media || !strings.Contains(media, "/") || contract == nil || !contract.File || !slices.Contains(o.OperationIDs, id) {
			return nil, errors.New("openapi: invalid file media type or selection")
		}
	}
	paths := map[string]object{}
	templates := map[string]string{}
	for i, d := range ds {
		c := contracts[d.OperationID]
		if d.OperationID != o.OperationIDs[i] || c == nil || c.RequestType == nil {
			return nil, errors.New("openapi: expected compiled DTO operation")
		}
		method := strings.ToLower(d.Method)
		if !slices.Contains([]string{"get", "post", "put", "delete", "head", "patch", "options", "trace"}, method) {
			return nil, fmt.Errorf("openapi: unsupported method for %s", d.OperationID)
		}
		if err := checkPath(d.Path, c, templates); err != nil {
			return nil, fmt.Errorf("openapi: %s: %w", d.OperationID, err)
		}
		if paths[d.Path] == nil {
			paths[d.Path] = object{}
		}
		if _, exists := paths[d.Path][method]; exists {
			return nil, errors.New("openapi: duplicate path and method")
		}
		op := object{"operationId": d.OperationID, "responses": responses(c, d.Method, o.FileMediaTypes[d.OperationID]), "x-access": d.Access}
		if d.Summary != "" {
			op["summary"] = d.Summary
		}
		if len(d.Tags) > 0 {
			op["tags"] = d.Tags
		}
		if d.Pagination != nil {
			op["x-pagination"] = d.Pagination
		}
		if err := parameters(op, c); err != nil {
			return nil, fmt.Errorf("openapi: %s: %w", d.OperationID, err)
		}
		paths[d.Path][method] = op
	}
	return json.Marshal(object{"openapi": "3.1.1", "info": object{"title": o.Title, "version": o.Version}, "paths": paths})
}

var placeholder = regexp.MustCompile(`\{[A-Za-z_][A-Za-z0-9_-]*\}`)

func checkPath(path string, c *router.Contract, seen map[string]string) error {
	shape := placeholder.ReplaceAllString(path, "#")
	if strings.ContainsAny(shape, "{}*") || seen[shape] != "" && seen[shape] != path {
		return errors.New("unsupported or ambiguous path template")
	}
	seen[shape] = path
	keys := map[string]bool{}
	for _, p := range c.Parameters {
		if p.Source == "path" {
			keys[p.Name] = true
		}
	}
	for _, part := range placeholder.FindAllString(path, -1) {
		name := part[1 : len(part)-1]
		if !keys[name] {
			return errors.New("missing or repeated path parameter")
		}
		delete(keys, name)
	}
	if len(keys) > 0 {
		return errors.New("unmatched path parameter")
	}
	return nil
}

func required(p router.Parameter) bool {
	rules := strings.Split(p.Rules, ",")
	return p.Source == "path" || !p.HasDefault && (slices.Contains(rules, "present") || slices.Contains(rules, "required"))
}

func parameters(op object, c *router.Contract) error {
	var params []object
	body := object{"type": "object", "properties": object{}, "additionalProperties": c.IgnoreUnknown}
	parents := map[string]object{"": body}
	for _, p := range c.Parameters {
		if p.WireType == nil {
			return errors.New("missing parameter type")
		}
		schema, child := inputSchema(p)
		if p.Source == "path" || p.Source == "query" {
			params = append(params, object{"name": p.Name, "in": p.Source, "required": required(p), "schema": schema})
			continue
		}
		if p.Source != c.BodySource {
			return errors.New("inconsistent body source")
		}
		prefix, name := "", p.Name
		if i := strings.LastIndex(p.Name, "."); i >= 0 {
			prefix, name = p.Name[:i], p.Name[i+1:]
		}
		parent := parents[prefix]
		if parent == nil {
			return errors.New("missing parent schema")
		}
		parent["properties"].(object)[name] = schema
		if child != nil {
			child["additionalProperties"] = c.IgnoreUnknown
			parents[p.Name] = child
		}
		if required(p) {
			names, _ := parent["required"].([]string)
			parent["required"] = append(names, name)
		}
	}
	if len(params) > 0 {
		op["parameters"] = params
	}
	if c.BodySource != "" {
		media := "application/json"
		if c.BodySource == "form" {
			media = "application/x-www-form-urlencoded"
		}
		op["requestBody"] = object{"required": c.BodySource == "json" || body["required"] != nil, "content": object{media: object{"schema": body}}}
	}
	return nil
}

func responses(c *router.Contract, method, media string) object {
	result := object{"description": http.StatusText(c.Status)}
	if method != "HEAD" && c.Status != http.StatusNoContent {
		if c.File {
			if media == "" {
				media = "*/*"
			}
			result["content"] = object{media: object{"schema": object{"type": "string", "format": "binary"}}}
		} else {
			data := object{"type": "null"}
			if c.ResponseType != nil {
				budget := 1024
				data = responseSchema(c.ResponseType, 0, &budget)
			}
			if c.Envelope {
				data = object{"type": "object", "required": []string{"code", "message", "success", "data", "timestamp", "traceId"}, "properties": object{
					"code": scalar("integer"), "message": scalar("string"), "success": scalar("boolean"), "timestamp": scalar("integer"), "traceId": scalar("string"), "data": data}}
			}
			result["content"] = object{"application/json": object{"schema": data}}
		}
	}
	return object{strconv.Itoa(c.Status): result, "default": object{"description": "Request failed"}}
}
