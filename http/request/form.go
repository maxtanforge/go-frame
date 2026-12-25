package request

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"reflect"
	"unicode/utf8"

	"github.com/maxtanforge/go-frame/validation"
)

func readForm(w http.ResponseWriter, r *http.Request, limit int64) (url.Values, error) {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/x-www-form-urlencoded" {
		return nil, inputFailure(415)
	}
	if r.Body == nil {
		return nil, inputFailure(400)
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if r.Context().Err() != nil {
		return nil, r.Context().Err()
	}
	if err != nil {
		return nil, bodyFailure(err)
	}
	values, err := url.ParseQuery(string(raw))
	if err != nil {
		return nil, inputFailure(400)
	}
	return values, nil
}

func bodyFailure(err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	var large *http.MaxBytesError
	if errors.As(err, &large) {
		return inputFailure(413)
	}
	return inputFailure(400)
}

// DecodeFormValues binds previously bounded multipart fields to a fresh Form DTO.
// It never reads URL query values or interprets nested key notation.
func (p *Prepared[T]) DecodeFormValues(values url.Values) (T, map[string]validation.FieldState, error) {
	var out T
	states, err := p.DecodeFormValuesInto(values, &out)
	return out, states, err
}

// DecodeFormValuesInto binds bounded multipart fields to a fresh DTO or to
// a DTO whose path fields were already decoded by a separate schema.
func (p *Schema) DecodeFormValuesInto(values url.Values, out any) (map[string]validation.FieldState, error) {
	states := map[string]validation.FieldState{}
	v := reflect.ValueOf(out)
	if p == nil || p.options.Source != Form || v.Kind() != reflect.Pointer || v.IsNil() || v.Elem().Type() != p.typ {
		return states, ErrSchema
	}
	data := make(map[string]any, len(values))
	var size int64
	if len(values) > p.options.MaxFields {
		return states, inputFailure(413)
	}
	for k, items := range values {
		if len(items) > p.options.MaxItems {
			return states, inputFailure(413)
		}
		if !utf8.ValidString(k) {
			return states, inputFailure(400)
		}
		size += int64(len(k))
		for _, v := range items {
			if !utf8.ValidString(v) {
				return states, inputFailure(400)
			}
			size += int64(len(v))
		}
		if size > p.options.MaxBytes {
			return states, inputFailure(413)
		}
		data[k] = items
	}
	issues := []validation.Issue{}
	bindPreparedObject(v.Elem(), p.fields, data, "", nil, states, &issues, p.options)
	if len(issues) > 0 {
		return states, validation.NewErrors(p.OrderIssues(issues)...)
	}
	return states, nil
}
