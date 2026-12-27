// Package bindplan shares validation policy between static and Meta HTTP bindings.
package bindplan

import (
	"cmp"
	"errors"
	"reflect"

	"github.com/maxtanforge/go-frame/http/request"
	"github.com/maxtanforge/go-frame/validation"
	"github.com/maxtanforge/go-frame/validation/tags"
)

// Prepare compiles validation against the already resolved decoder policy.
// Only a split path/body DTO has a prefix. The selector must not run twice.
func Prepare(t reflect.Type, schema *request.Schema, prefix string, limits request.Options, opts tags.Options) (*tags.Prepared, error) {
	opts.MaxDepth = cmp.Or(opts.MaxDepth, limits.MaxDepth)
	opts.MaxFields = cmp.Or(opts.MaxFields, limits.MaxFields)
	if schema != nil {
		opts.DefaultInputs = schema.DefaultInputs(prefix)
	}
	return tags.Prepare(t, opts)
}

// SplitIssues admits only direct, well-formed field collections for merging.
// A wrapped collection may be a private cause of a different error.
func SplitIssues(err error) (*validation.Errors, error) {
	if err == nil {
		return nil, nil
	}
	issues, ok := err.(*validation.Errors) //nolint:errorlint // Never unwrap private causes into public diagnostics.
	if ok && issues == nil {
		return nil, validation.ErrSchema
	}
	if !ok || errors.Is(issues, validation.ErrSchema) {
		return nil, err
	}
	return issues, nil
}
