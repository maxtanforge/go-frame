package router

import (
	"errors"
	"slices"

	"github.com/maxtanforge/go-frame/pagination"
	"github.com/maxtanforge/go-frame/telemetry/operation"
)

// Description is the documentation view of a selected route. It deliberately
// excludes internal policy, Go types, validator arguments and raw defaults.
type Description struct {
	Method      string                 `json:"method"`
	Path        string                 `json:"path"`
	OperationID string                 `json:"operation_id"`
	Version     string                 `json:"version,omitempty"`
	Summary     string                 `json:"summary,omitempty"`
	Tags        []string               `json:"tags,omitempty"`
	Access      string                 `json:"access"`
	Parameters  []ParameterDescription `json:"parameters,omitempty"`
	Pagination  *pagination.Policy     `json:"pagination,omitempty"`
	Status      int                    `json:"status"`
	File        bool                   `json:"file,omitempty"`
	Envelope    bool                   `json:"envelope"`
}

// ParameterDescription contains public wire names and presence semantics.
type ParameterDescription struct {
	Multiple   bool   `json:"multiple,omitempty"`
	Name       string `json:"name"`
	Source     string `json:"source"`
	Nullable   bool   `json:"nullable,omitempty"`
	Optional   bool   `json:"optional,omitempty"`
	HasDefault bool   `json:"has_default,omitempty"`
}

func (c *Contract) validate() error {
	if c == nil {
		return nil
	}
	if c.OperationID != "" && !validMiddlewareName(c.OperationID) || !operation.TextValid(c.Summary, 512) || !operation.TextValid(c.Module, 128) || !operation.TextValid(c.Version, 32) || len(c.Tags) > 32 {
		return errors.New("router: invalid contract metadata")
	}
	for _, tag := range c.Tags {
		if tag == "" || !operation.TextValid(tag, 128) {
			return errors.New("router: invalid contract tag")
		}
	}
	if c.Pagination != nil {
		return c.Pagination.Validate()
	}
	return nil
}

// Describe returns only explicitly selected operations, in caller order.
// Unknown or repeated IDs reject the whole selection. No IDs selects nothing.
func (r *Declared) Describe(operationIDs ...string) ([]Description, error) {
	if len(operationIDs) == 0 {
		return []Description{}, nil
	}
	// Index the selection, not the entire route catalog. A nil value means
	// the requested ID has not yet been found in the compiled policies.
	byID := make(map[string]*RoutePolicy, len(operationIDs))
	for _, id := range operationIDs {
		byID[id] = nil
	}
	remaining := len(byID)
	for i := range r.policies {
		p := &r.policies[i]
		c := p.Contract
		if c == nil || c.OperationID == "" {
			continue
		}
		if match, wanted := byID[c.OperationID]; wanted && match == nil {
			byID[c.OperationID] = p
			remaining--
			if remaining == 0 {
				break
			}
		}
	}
	if remaining != 0 || len(byID) != len(operationIDs) {
		return nil, errors.New("router: unknown or repeated description operation ID")
	}
	out := make([]Description, 0, len(operationIDs))
	for _, id := range operationIDs {
		p := byID[id]
		c := p.Contract
		d := Description{Method: p.Method, Path: p.Path, OperationID: id, Version: c.Version, Summary: c.Summary, Tags: slices.Clone(c.Tags), Status: c.Status, Envelope: c.Envelope, File: c.File, Access: "authenticated"}
		if p.ResourceAccess {
			d.Access = "resource"
		} else if p.Public {
			d.Access = "public"
		}
		if c.Pagination != nil {
			policy := *c.Pagination
			d.Pagination = &policy
		}
		for _, param := range c.Parameters {
			d.Parameters = append(d.Parameters, ParameterDescription{Multiple: param.Multiple, Name: param.Name, Source: param.Source, Nullable: param.Nullable, Optional: param.Optional, HasDefault: param.HasDefault})
		}
		out = append(out, d)
	}
	return out, nil
}

// Describe returns independent documentation for the selected operations.
func (r *Authenticated) Describe(operationIDs ...string) ([]Description, error) {
	return (*Declared)(r).Describe(operationIDs...)
}
