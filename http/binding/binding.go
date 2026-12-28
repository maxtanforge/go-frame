// Package binding composes prepared DTO decoding, validation and typed handlers.
// It is optional: request and respond do not depend on the tag validation engine.
package binding

import (
	"context"
	"errors"
	"net/http"
	"reflect"

	"github.com/maxtanforge/go-frame/http/httperror"
	"github.com/maxtanforge/go-frame/http/internal/bindplan"
	"github.com/maxtanforge/go-frame/http/request"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/internal/errdetail"
	"github.com/maxtanforge/go-frame/validation"
	"github.com/maxtanforge/go-frame/validation/tags"
)

// Options configures decode limits, validation messages, path extraction and
// business callback error mapping. Options are captured when a handler is built.
type Options struct {
	Limits     request.Options
	Validation tags.Options
	PathParams func(*http.Request) map[string]string
	// MapError maps business callback errors only, never decoding or validation
	// errors. Cancellation and deadline errors bypass it. A nil result retains
	// the original error, whose cause is preserved in every mapped result.
	// The mapper is shared across requests; callers must make it concurrency-safe.
	MapError func(error) error
}

func mapCallbackError(ctx context.Context, err error, mapper func(error) error) error {
	if err == nil || mapper == nil || errdetail.ContextError(ctx) != nil ||
		errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	err = respond.Failure(ctx, "handler", err)
	return errdetail.PreserveCause(mapper(err), err)
}

// Custom context failures are terminal infrastructure errors, rather than
// public field collections hidden inside a joined error. Preserve explicit
// application/schema/limit policies and retain the original cause for logging.
func customValidationError(err error) error {
	if err == nil || errors.Is(err, validation.ErrSchema) || errors.Is(err, validation.ErrLimit) {
		return err
	}
	var app *httperror.Error
	if errors.As(err, &app) && app != nil {
		return err
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return &httperror.Error{Status: http.StatusInternalServerError, Message: "服务处理异常", Err: err}
	}
	return err
}

// Query binds a flat query-string DTO; defaults apply to absent inputs only.
func Query[Req, Res any](handler func(context.Context, *Req) (*Res, error), options ...Options) (http.Handler, error) {
	return prepare(request.Query, handler, options...)
}

// JSON binds one JSON body. Duplicate keys are invalid. RejectUnknown opts into strict DTO fields.
func JSON[Req, Res any](handler func(context.Context, *Req) (*Res, error), options ...Options) (http.Handler, error) {
	return prepare(request.JSON, handler, options...)
}

// Path binds router-decoded parameters; Options.PathParams supplies them.
func Path[Req, Res any](handler func(context.Context, *Req) (*Res, error), options ...Options) (http.Handler, error) {
	return prepare(request.Path, handler, options...)
}

type decoder[T any] struct {
	input      *request.Prepared[T]
	rules      *tags.Prepared
	pathParams func(*http.Request) map[string]string
	mapError   func(error) error
}

func newDecoder[T any](source request.Source, options ...Options) (*decoder[T], error) {
	if len(options) > 1 {
		return nil, validation.ErrSchema
	}
	o := Options{}
	if len(options) == 1 {
		o = options[0]
	}
	if source == request.Path && o.PathParams == nil {
		return nil, validation.ErrSchema
	}
	o.Limits.Source = source
	p, err := request.Prepare[T](o.Limits)
	if err != nil {
		return nil, err
	}
	v, err := bindplan.Prepare(reflect.TypeFor[T](), p.Schema, "", o.Limits, o.Validation)
	if err != nil {
		return nil, err
	}
	d := &decoder[T]{input: p, rules: v, mapError: o.MapError}
	if source == request.Path {
		d.pathParams = o.PathParams
	}
	return d, nil
}
func (d *decoder[T]) decode(w http.ResponseWriter, r *http.Request) (T, error) {
	var params map[string]string
	if d.pathParams != nil {
		params = d.pathParams(r)
	}
	out, states, err := d.input.Decode(w, r, params)
	return d.validate(r.Context(), out, states, err)
}

func (d *decoder[T]) validate(ctx context.Context, out T, states map[string]validation.FieldState, err error) (T, error) {
	return out, ValidateDecoded(ctx, &out, states, err, d.input.Schema, d.rules)
}

// ValidateDecoded applies the same issue ordering, limits and custom
// validation as static binding to a dynamically compiled request.
func ValidateDecoded(ctx context.Context, out any, states map[string]validation.FieldState, err error, input *request.Schema, rules *tags.Prepared) error {
	if ctx == nil || input == nil || rules == nil {
		return validation.ErrSchema
	}
	bound, hard := bindplan.SplitIssues(err)
	if hard != nil {
		return hard
	}
	if err := errdetail.ContextError(ctx); err != nil {
		return err
	}
	fieldErr, customErr := rules.Collect(out, states)
	if err := errdetail.ContextError(ctx); err != nil {
		return err
	}
	if bound == nil && fieldErr == nil && customErr == nil {
		return nil
	}
	checked, hard := bindplan.SplitIssues(fieldErr)
	if hard != nil {
		return hard
	}
	custom, hard := bindplan.SplitIssues(customErr)
	if hard != nil {
		return customValidationError(hard)
	}
	var issues []validation.Issue
	if bound != nil {
		issues = rules.BindingIssues(bound, states)
	}
	if checked != nil {
		issues = append(issues, checked.Issues()...)
	}
	if len(issues) > 1 {
		issues = input.OrderIssues(issues)
	}
	if custom != nil {
		issues = append(issues, custom.Issues()...)
	}
	if err := errdetail.ContextError(ctx); err != nil {
		return err
	}
	if len(issues) > 0 {
		return validation.NewErrors(issues...)
	}
	return nil
}
func prepare[Req, Res any](source request.Source, handler func(context.Context, *Req) (*Res, error), options ...Options) (http.Handler, error) {
	if handler == nil {
		return nil, validation.ErrSchema
	}
	d, err := newDecoder[Req](source, options...)
	if err != nil {
		return nil, err
	}
	return respond.Adapter(func(w http.ResponseWriter, r *http.Request) (any, error) {
		in, err := d.decode(w, r)
		if err != nil {
			return nil, respond.Failure(r.Context(), "binding", err)
		}
		out, err := handler(r.Context(), &in)
		return out, mapCallbackError(r.Context(), err, d.mapError)
	}), nil
}

// JSONWithPath binds independent path and body DTOs. A failure in one source
// does not turn its values into defaults from another source.
func JSONWithPath[P, B, R any](handler func(context.Context, *P, *B) (*R, error), options ...Options) (http.Handler, error) {
	return preparePair(request.JSON, handler, options...)
}

// PathWithQuery binds independent path and query DTOs, reporting path issues first.
func PathWithQuery[P, Q, R any](handler func(context.Context, *P, *Q) (*R, error), options ...Options) (http.Handler, error) {
	return preparePair(request.Query, handler, options...)
}
func preparePair[P, B, R any](source request.Source, handler func(context.Context, *P, *B) (*R, error), options ...Options) (http.Handler, error) {
	if handler == nil {
		return nil, validation.ErrSchema
	}
	p, err := newDecoder[P](request.Path, options...)
	if err != nil {
		return nil, err
	}
	b, err := newDecoder[B](source, options...)
	if err != nil {
		return nil, err
	}
	return respond.Adapter(func(w http.ResponseWriter, r *http.Request) (any, error) {
		path, other, err := decodePair(p, b, w, r)
		if err != nil {
			return nil, respond.Failure(r.Context(), "binding", err)
		}
		out, err := handler(r.Context(), &path, &other)
		return out, mapCallbackError(r.Context(), err, p.mapError)
	}), nil
}

func decodePair[P, B any](p *decoder[P], b *decoder[B], w http.ResponseWriter, r *http.Request) (P, B, error) {
	var other B
	path, pe := p.decode(w, r)
	pissues, hard := bindplan.SplitIssues(pe)
	if hard != nil {
		return path, other, hard
	}
	other, be := b.decode(w, r)
	bissues, hard := bindplan.SplitIssues(be)
	if hard != nil {
		return path, other, hard
	}
	var issues []validation.Issue
	if pissues != nil {
		issues = append(issues, pissues.Issues()...)
	}
	if bissues != nil {
		issues = append(issues, bissues.Issues()...)
	}
	if len(issues) > 0 {
		return path, other, validation.NewErrors(issues...)
	}
	return path, other, nil
}
