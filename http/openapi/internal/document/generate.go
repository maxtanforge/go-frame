// Package document renders OpenAPI from explicitly selected wire contracts.
// It has no access to request handlers, route policies or business sentinels.
package document

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/maxtanforge/go-frame/internal/dtofields"
	"github.com/maxtanforge/go-frame/pagination"
)

// Options contains document-wide settings, including the application's
// millisecond timestamp type which has a custom JSON encoder.
type Options struct {
	ResponseScalars                                          map[reflect.Type]string
	ResponseEnums                                            []reflect.Type
	Title, Version, APIKeyHeader                             string
	BearerAuth, ErrorEnvelope, IncludeEnums, StrictResponses bool
	MillisTime                                               reflect.Type
}

// Operation combines the selected public metadata with its wire schema.
type Operation struct {
	OperationID, Method, Path, Access, Summary string
	Tags                                       []string
	Pagination                                 *pagination.Policy
	Parameters                                 []Parameter
	BodySource                                 string
	IgnoreUnknown                              bool
	Status                                     int
	ResponseType                               reflect.Type
	Envelope, File, AllowDynamic               bool
	FileMediaType                              string
	BusinessErrors                             []BusinessError
}

// Parameter omits labels and raw defaults. The binding contract owns presence.
type Parameter struct {
	Name, Source, Rules, Input                              string
	WireType                                                reflect.Type
	StringEncoded, Required, Optional, Nullable, HasDefault bool
	Multiple                                                bool
	MinFiles, MaxFiles                                      int
}

// BusinessError contains only values approved for the response.
type BusinessError struct {
	Status, Code int
	Message      string
}

type object map[string]any

var headerName = regexp.MustCompile("^[!#$%&'*+.^_`|~0-9A-Za-z-]+$")

func (o Options) security() (object, []object, error) {
	schemes := object{}
	var choices []object
	if o.BearerAuth {
		schemes["bearerAuth"] = object{"type": "http", "scheme": "bearer"}
		choices = append(choices, object{"bearerAuth": []string{}})
	}
	if name := o.APIKeyHeader; name != "" {
		if !headerName.MatchString(name) || (o.BearerAuth && strings.EqualFold(name, "Authorization")) {
			return nil, nil, errors.New("openapi: invalid or conflicting API key header")
		}
		schemes["apiKeyAuth"] = object{"type": "apiKey", "in": "header", "name": name}
		choices = append(choices, object{"apiKeyAuth": []string{}})
	}
	return schemes, choices, nil
}

// Generate builds the entire document before returning any bytes.
func Generate(ops []Operation, o Options) ([]byte, error) {
	schemes, security, err := o.security()
	if err != nil {
		return nil, err
	}
	types, err := o.responseTypes()
	if err != nil {
		return nil, err
	}
	components := object{}
	var incomplete []error
	paths := map[string]object{}
	templates := map[string]string{}
	for i := range ops {
		c := &ops[i]
		method := strings.ToLower(c.Method)
		if !slices.Contains([]string{"get", "post", "put", "delete", "head", "patch", "options", "trace"}, method) {
			return nil, fmt.Errorf("openapi: unsupported method for %s", c.OperationID)
		}
		if err := checkPath(c.Path, c.Parameters, templates); err != nil {
			return nil, fmt.Errorf("openapi: %s: %w", c.OperationID, err)
		}
		if paths[c.Path] == nil {
			paths[c.Path] = object{}
		}
		if _, exists := paths[c.Path][method]; exists {
			return nil, errors.New("openapi: duplicate path and method")
		}
		builder := responseBuilder{remaining: 1024, millisTime: o.MillisTime, declared: types}
		responses := builder.responses(c)
		op := object{"operationId": c.OperationID, "responses": responses, "x-access": c.Access}
		if c.Access == "authenticated" && len(security) > 0 {
			components["securitySchemes"] = schemes
			op["security"] = security
		}
		if method == "head" && len(c.BusinessErrors) > 0 {
			return nil, fmt.Errorf("openapi: HEAD operation %s cannot return business error bodies", c.OperationID)
		}
		if o.ErrorEnvelope && method != "head" {
			if components["schemas"] == nil {
				components["schemas"] = object{"Error": envelope(scalar("null"), object{"type": "boolean", "const": false})}
			}
			content := object{"application/json": object{"schema": object{"$ref": "#/components/schemas/Error"}}}
			responses["default"] = object{"description": "Request failed", "content": content}
			statuses := []int{400, 500}
			if c.Access != "public" {
				statuses = append(statuses, 401, 403)
			}
			if c.BodySource != "" {
				statuses = append(statuses, 413, 415)
			}
			for _, status := range statuses {
				responses[strconv.Itoa(status)] = object{"description": http.StatusText(status), "content": content}
			}
			addBusinessErrors(responses, content, c.BusinessErrors)
		}
		if o.StrictResponses && builder.reason != "" && !c.AllowDynamic {
			reason := builder.reason
			if builder.path != "" {
				reason += " at data" + builder.path
			}
			incomplete = append(incomplete, fmt.Errorf("openapi: %s %s %s: %s", c.OperationID, c.Method, c.Path, reason))
		}
		if c.Summary != "" {
			op["summary"] = c.Summary
		}
		if len(c.Tags) > 0 {
			op["tags"] = c.Tags
		}
		if c.Pagination != nil {
			op["x-pagination"] = c.Pagination
		}
		if err := parameters(op, c, o.IncludeEnums); err != nil {
			return nil, fmt.Errorf("openapi: %s: %w", c.OperationID, err)
		}
		paths[c.Path][method] = op
	}
	if len(incomplete) > 0 {
		return nil, errors.Join(incomplete...)
	}
	document := object{"openapi": "3.1.1", "info": object{"title": o.Title, "version": o.Version}, "paths": paths}
	if len(components) > 0 {
		document["components"] = components
	}
	return json.Marshal(document)
}

func addBusinessErrors(responses, content object, rules []BusinessError) {
	if len(rules) == 0 {
		return
	}
	byStatus := make(map[int][]object)
	for _, r := range rules {
		byStatus[r.Status] = append(byStatus[r.Status], object{"code": r.Code, "message": r.Message})
	}
	for status, codes := range byStatus {
		description := http.StatusText(status)
		if description == "" {
			description = "Request failed"
		}
		responses[strconv.Itoa(status)] = object{
			"description": description, "content": content, "x-business-errors": codes,
		}
	}
}

var placeholder = regexp.MustCompile(`\{[A-Za-z_][A-Za-z0-9_-]*\}`)

func checkPath(path string, fields []Parameter, seen map[string]string) error {
	shape := placeholder.ReplaceAllString(path, "#")
	if strings.ContainsAny(shape, "{}*") || seen[shape] != "" && seen[shape] != path {
		return errors.New("unsupported or ambiguous path template")
	}
	seen[shape] = path
	keys := map[string]bool{}
	for _, p := range fields {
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

func parameters(op object, c *Operation, includeEnums bool) error {
	var params []object
	body := object{"type": "object", "properties": object{}, "additionalProperties": c.IgnoreUnknown}
	parents := map[string]object{"": body}
	for _, p := range c.Parameters {
		if p.Source == "file" && c.BodySource == "multipart" {
			file := object{"type": "string", "format": "binary"}
			if p.Multiple {
				file = object{"type": "array", "items": file}
				if p.MinFiles > 0 {
					file["minItems"] = p.MinFiles
				}
				if p.MaxFiles > 0 {
					file["maxItems"] = p.MaxFiles
				}
			}
			if p.Required {
				names, _ := body["required"].([]string)
				body["required"] = append(names, p.Name)
			}
			body["properties"].(object)[p.Name] = file
			continue
		}
		if p.WireType == nil {
			return errors.New("missing parameter type")
		}
		in, valid := dtofields.ParseInput(p.Input)
		if !valid {
			return fmt.Errorf("invalid input policy for %s", p.Name)
		}
		schema, child := inputSchema(p, in, includeEnums)
		if schema == nil {
			return fmt.Errorf("invalid enum for %s", p.Name)
		}
		if p.Source == "path" || p.Source == "query" {
			params = append(params, object{"name": p.Name, "in": p.Source, "required": p.Required, "schema": schema})
			continue
		}
		if p.Source != c.BodySource && !(c.BodySource == "multipart" && p.Source == "form") {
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
		if p.Required {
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
		} else if c.BodySource == "multipart" {
			media = "multipart/form-data"
		}
		op["requestBody"] = object{"required": c.BodySource == "json" || c.BodySource == "multipart" || body["required"] != nil, "content": object{media: object{"schema": body}}}
	}
	return nil
}

func envelope(data, success object) object {
	return object{"type": "object", "required": []string{"code", "message", "success", "data", "timestamp", "traceId"}, "properties": object{
		"code": scalar("integer"), "message": scalar("string"), "success": success, "timestamp": scalar("integer"), "traceId": scalar("string"), "data": data}}
}

func (b *responseBuilder) responses(c *Operation) object {
	result := object{"description": http.StatusText(c.Status)}
	if !strings.EqualFold(c.Method, "HEAD") && c.Status != http.StatusNoContent {
		if c.File {
			media := c.FileMediaType
			if media == "" {
				media = "*/*"
			}
			result["content"] = object{media: object{"schema": object{"type": "string", "format": "binary"}}}
		} else {
			data := object{"type": "null"}
			if c.ResponseType != nil {
				data = b.schema(c.ResponseType, 0)
			}
			if c.Envelope {
				data = envelope(data, scalar("boolean"))
			}
			result["content"] = object{"application/json": object{"schema": data}}
		}
	}
	return object{strconv.Itoa(c.Status): result, "default": object{"description": "Request failed"}}
}
