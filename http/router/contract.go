package router

import (
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/maxtanforge/go-frame/http/request"
	"github.com/maxtanforge/go-frame/pagination"
)

// Meta marks an embedded DTO field carrying an endpoint declaration.
type Meta = request.RouteMeta

// RouteLog controls successful access logging for one declared route.
// A positive threshold replaces the router threshold. Zero inherits it.
type RouteLog struct {
	QuietSuccess  bool
	SlowThreshold time.Duration
}

// Contract describes the public shape of a declared operation without request values.
type Contract struct {
	AccessLog     RouteLog           `json:"-"`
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
	StringEncoded bool         `json:"-"` // JSON ,string encodes the validated value as text.
	MinFiles      int          `json:"min_files,omitempty"`
	MaxFiles      int          `json:"max_files,omitempty"`
	Multiple      bool         `json:"multiple,omitempty"` // A multipart file field may repeat.
	WireType      reflect.Type `json:"-"`
	Label         string       `json:"label,omitempty"`
	Source        string       `json:"source"`
	Name          string       `json:"name"`
	Type          string       `json:"type"`
	Rules         string       `json:"rules,omitempty"`
	Nullable      bool         `json:"nullable,omitempty"`
	Optional      bool         `json:"optional,omitempty"`
	Input         string       `json:"input,omitempty"`
	HasDefault    bool         `json:"has_default,omitempty"`
	Default       string       `json:"default,omitempty"`
}

// Required reports whether omission of this parameter is rejected by the
// built-in presence rules. Rules following dive apply only to elements.
func (p Parameter) Required() bool {
	if p.Source == "file" {
		return p.MinFiles > 0
	}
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
