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

	"github.com/maxtanforge/go-frame/http/httperror"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/internal/dtofields"
	"github.com/maxtanforge/go-frame/internal/isnil"
)

// Catalog is implemented by router.Declared and router.Authenticated.
type Catalog interface {
	Describe(...string) ([]router.Description, error)
	Policies() []router.RoutePolicy
}

// Options selects the document identity and the operations allowed to appear.
type Options struct {
	// BearerAuth and APIKeyHeader document alternative credentials for
	// authenticated operations only. Neither configures the runtime verifier.
	BearerAuth   bool
	APIKeyHeader string
	// ErrorEnvelope documents respond.WriteError as the default failure body.
	ErrorEnvelope bool
	// BusinessErrors publishes selected mappings per operation under
	// x-business-errors. Requires ErrorEnvelope and a non-HEAD operation.
	BusinessErrors map[string]*httperror.Mapper
	// IncludeEnums publishes simple oneof choices from selected DTO fields.
	IncludeEnums bool
	// StrictResponses rejects selected JSON responses with unspecified
	// schemas, including nested fields. AllowDynamicResponses lists explicit
	// operation IDs exempt from this check during gradual migration.
	StrictResponses       bool
	AllowDynamicResponses []string
	// FileMediaTypes maps selected file operations to known response media types.
	// Unspecified file types use a wildcard.
	FileMediaTypes map[string]string
	Title, Version string
	OperationIDs   []string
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

// Generate returns one JSON document. Invalid selections fail atomically.
// It never registers a documentation endpoint.
func Generate(api Catalog, o Options) ([]byte, error) {
	if isnil.Check(api) || strings.TrimSpace(o.Title) == "" || strings.TrimSpace(o.Version) == "" || len(o.OperationIDs) == 0 {
		return nil, errors.New("openapi: catalog, title, version and operation IDs required")
	}
	schemes, security, err := o.security()
	if err != nil {
		return nil, err
	}
	components := object{}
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
	business := make(map[string][]httperror.Rule, len(o.BusinessErrors))
	for id, mapper := range o.BusinessErrors {
		rules := mapper.Rules()
		if !o.ErrorEnvelope || len(rules) == 0 || !slices.Contains(o.OperationIDs, id) {
			return nil, errors.New("openapi: business errors require a selected operation, rules and error envelope")
		}
		business[id] = rules
	}
	dynamic := map[string]bool{}
	for _, id := range o.AllowDynamicResponses {
		if !o.StrictResponses || dynamic[id] || !slices.Contains(o.OperationIDs, id) {
			return nil, errors.New("openapi: invalid dynamic response selection")
		}
		dynamic[id] = true
	}
	var incomplete []error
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
		builder := responseBuilder{remaining: 1024}
		responses := builder.responses(c, d.Method, o.FileMediaTypes[d.OperationID])
		op := object{"operationId": d.OperationID, "responses": responses, "x-access": d.Access}
		if d.Access == "authenticated" && len(security) > 0 {
			components["securitySchemes"] = schemes
			op["security"] = security
		}
		if method == "head" && len(business[d.OperationID]) > 0 {
			return nil, fmt.Errorf("openapi: HEAD operation %s cannot return business error bodies", d.OperationID)
		}
		if o.ErrorEnvelope && method != "head" {
			if components["schemas"] == nil {
				components["schemas"] = object{"Error": envelope(scalar("null"), object{"type": "boolean", "const": false})}
			}
			content := object{"application/json": object{"schema": object{"$ref": "#/components/schemas/Error"}}}
			responses["default"] = object{"description": "Request failed", "content": content}
			statuses := []int{400, 500}
			if d.Access != "public" {
				statuses = append(statuses, 401, 403)
			}
			if c.BodySource != "" {
				statuses = append(statuses, 413, 415)
			}
			for _, status := range statuses {
				responses[strconv.Itoa(status)] = object{"description": http.StatusText(status), "content": content}
			}
			addBusinessErrors(responses, content, business[d.OperationID])
		}
		if o.StrictResponses && builder.reason != "" && !dynamic[d.OperationID] {
			incomplete = append(incomplete, fmt.Errorf("openapi: %s %s %s: %s", d.OperationID, d.Method, d.Path, builder.reason))
		}
		if d.Summary != "" {
			op["summary"] = d.Summary
		}
		if len(d.Tags) > 0 {
			op["tags"] = d.Tags
		}
		if d.Pagination != nil {
			op["x-pagination"] = d.Pagination
		}
		if err := parameters(op, c, o.IncludeEnums); err != nil {
			return nil, fmt.Errorf("openapi: %s: %w", d.OperationID, err)
		}
		paths[d.Path][method] = op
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

func addBusinessErrors(responses, content object, rules []httperror.Rule) {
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

func parameters(op object, c *router.Contract, includeEnums bool) error {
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
			if p.Required() {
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
		if p.Source == "path" || p.Source == "query" {
			params = append(params, object{"name": p.Name, "in": p.Source, "required": p.Required(), "schema": schema})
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
		if p.Required() {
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

func (b *responseBuilder) responses(c *router.Contract, method, media string) object {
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

// NewHandler generates a private document snapshot once, before registration.
// The caller owns path selection and access control.
func NewHandler(api Catalog, o Options) (http.Handler, error) {
	data, err := Generate(api, o)
	if err != nil {
		return nil, err
	}
	length := strconv.Itoa(len(data))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Length", length)
		if r.Method == http.MethodGet {
			_, _ = w.Write(data)
		}
	}), nil
}
