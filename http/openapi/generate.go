// Package openapi generates opt-in OpenAPI 3.1 documents from compiled routes.
package openapi

import (
	"errors"
	"mime"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/maxtanforge/go-frame/http/httperror"
	"github.com/maxtanforge/go-frame/http/openapi/internal/document"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/internal/isnil"
)

// Catalog is implemented by router.Declared and router.Authenticated.
// Describe must preserve selection order. Each selected ID must match one
// policy with the same method and path.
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
	// ResponseScalars declares the JSON kind of named response types with
	// custom encoders. Keys are non-pointer types. Values are string, number,
	// integer or boolean. Text-only encoders require string. Runtime encoding is unchanged.
	ResponseScalars map[reflect.Type]string
	// ResponseEnums selects plain EnumValues types for response schemas.
	// Requires IncludeEnums. Custom encoders cannot be response enums.
	ResponseEnums []reflect.Type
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

// Generate returns one JSON document. Invalid selections fail atomically.
// It never registers a documentation endpoint.
func Generate(api Catalog, o Options) ([]byte, error) {
	if isnil.Check(api) || strings.TrimSpace(o.Title) == "" || strings.TrimSpace(o.Version) == "" || len(o.OperationIDs) == 0 {
		return nil, errors.New("openapi: catalog, title, version and operation IDs required")
	}
	ops, err := o.selectOperations(api)
	if err != nil {
		return nil, err
	}
	return document.Generate(ops, document.Options{
		Title: o.Title, Version: o.Version, BearerAuth: o.BearerAuth, APIKeyHeader: o.APIKeyHeader,
		ErrorEnvelope: o.ErrorEnvelope, IncludeEnums: o.IncludeEnums, StrictResponses: o.StrictResponses,
		MillisTime:      reflect.TypeFor[respond.MillisTime](),
		ResponseScalars: o.ResponseScalars, ResponseEnums: o.ResponseEnums,
	})
}

// Join public descriptions with binding metadata only for selected IDs.
// Catalog implementations may obtain their two snapshots independently.
func (o Options) selectOperations(api Catalog) ([]document.Operation, error) {
	ids := o.OperationIDs
	ds, err := api.Describe(slices.Clone(ids)...)
	if err != nil {
		return nil, err
	}
	if len(ds) != len(ids) {
		return nil, errors.New("openapi: incomplete selection")
	}
	ops := make([]document.Operation, len(ids))
	byID := make(map[string]*document.Operation, len(ids))
	for i, id := range ids {
		if byID[id] != nil || id == "" || ds[i].OperationID != id {
			return nil, errors.New("openapi: invalid operation selection")
		}
		byID[id] = &ops[i]
		ops[i] = document.Operation{
			Method: ds[i].Method, Path: ds[i].Path, Access: ds[i].Access, Summary: ds[i].Summary,
			Tags: ds[i].Tags, Pagination: ds[i].Pagination,
		}
	}
	for _, p := range api.Policies() {
		c := p.Contract
		if c == nil {
			continue
		}
		op := byID[c.OperationID]
		if op == nil {
			continue
		}
		if op.OperationID != "" || op.Method != p.Method || op.Path != p.Path {
			return nil, errors.New("openapi: inconsistent or duplicate operation policy")
		}
		if c.RequestType == nil {
			return nil, errors.New("openapi: expected compiled DTO operation")
		}
		bindContract(op, c)
	}
	for i := range ops {
		if ops[i].OperationID == "" {
			return nil, errors.New("openapi: missing operation policy")
		}
	}
	if err := o.applyOptions(byID); err != nil {
		return nil, err
	}
	return ops, nil
}

func (o Options) applyOptions(byID map[string]*document.Operation) error {
	for id, media := range o.FileMediaTypes {
		parsed, params, err := mime.ParseMediaType(media)
		op := byID[id]
		if err != nil || len(params) != 0 || parsed != media || !strings.Contains(media, "/") || op == nil || !op.File {
			return errors.New("openapi: invalid file media type or selection")
		}
		op.FileMediaType = media
	}
	for id, mapper := range o.BusinessErrors {
		rules := mapper.Rules()
		op := byID[id]
		if !o.ErrorEnvelope || len(rules) == 0 || op == nil {
			return errors.New("openapi: business errors require a selected operation, rules and error envelope")
		}
		for _, rule := range rules {
			op.BusinessErrors = append(op.BusinessErrors, document.BusinessError{
				Status: rule.Status, Code: rule.Code, Message: rule.Message,
			})
		}
	}
	for _, id := range o.AllowDynamicResponses {
		op := byID[id]
		if !o.StrictResponses || op == nil || op.AllowDynamic {
			return errors.New("openapi: invalid dynamic response selection")
		}
		op.AllowDynamic = true
	}
	return nil
}

func bindContract(op *document.Operation, c *router.Contract) {
	op.OperationID = c.OperationID
	op.BodySource, op.IgnoreUnknown = c.BodySource, c.IgnoreUnknown
	op.Status, op.ResponseType = c.Status, c.ResponseType
	op.File, op.Envelope = c.File, c.Envelope
	op.Parameters = make([]document.Parameter, len(c.Parameters))
	for i, p := range c.Parameters {
		op.Parameters[i] = document.Parameter{
			Name: p.Name, Source: p.Source, WireType: p.WireType, StringEncoded: p.StringEncoded,
			Required: p.Required(), Rules: p.Rules, Input: p.Input, Optional: p.Optional,
			Nullable: p.Nullable, HasDefault: p.HasDefault,
			Multiple: p.Multiple, MinFiles: p.MinFiles, MaxFiles: p.MaxFiles,
		}
	}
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
