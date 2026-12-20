package router

import (
	"reflect"
	"slices"
	"strings"

	"github.com/maxtanforge/go-frame/http/request"
	"github.com/maxtanforge/go-frame/pagination"
)

// Meta marks an embedded DTO field carrying an endpoint declaration.
type Meta = request.RouteMeta

// Contract describes the public shape of a declared operation without request values.
type Contract struct {
	IgnoreUnknown bool               `json:"ignore_unknown,omitempty"`
	Pagination    *pagination.Policy `json:"pagination,omitempty"`
	BodySource    string             `json:"body_source,omitempty"`
	RequestType   reflect.Type       `json:"-"`
	ResponseType  reflect.Type       `json:"-"`
	Envelope      bool               `json:"envelope"`
	OperationID   string             `json:"operation_id,omitempty"`
	Module        string             `json:"module,omitempty"`
	Version       string             `json:"version,omitempty"`
	Summary       string             `json:"summary,omitempty"`
	Tags          []string           `json:"tags,omitempty"`
	Parameters    []Parameter        `json:"parameters,omitempty"`
	Response      string             `json:"response,omitempty"`
	Status        int                `json:"status"`
	File          bool               `json:"file,omitempty"`
}

// Parameter describes one bound field, including nested paths.
type Parameter struct {
	WireType   reflect.Type `json:"-"`
	Label      string       `json:"label,omitempty"`
	Source     string       `json:"source"`
	Name       string       `json:"name"`
	Type       string       `json:"type"`
	Rules      string       `json:"rules,omitempty"`
	Nullable   bool         `json:"nullable,omitempty"`
	Optional   bool         `json:"optional,omitempty"`
	Input      string       `json:"input,omitempty"`
	HasDefault bool         `json:"has_default,omitempty"`
	Default    string       `json:"default,omitempty"`
}

// Required reports whether omission of this parameter is rejected by the
// built-in presence rules. Rules following dive apply only to elements.
func (p Parameter) Required() bool {
	if p.Source == "path" {
		return true
	}
	for rule := range strings.SplitSeq(p.Rules, ",") {
		switch rule {
		case "present":
			return true
		case "required":
			if !p.Optional && !p.HasDefault {
				return true
			}
		case "omitempty", "dive":
			return false
		}
	}
	return false
}

func (c *Contract) clone() *Contract {
	if c == nil {
		return nil
	}
	out := *c
	if c.Pagination != nil {
		p := *c.Pagination
		out.Pagination = &p
	}
	out.Tags = slices.Clone(c.Tags)
	out.Parameters = slices.Clone(c.Parameters)
	return &out
}
