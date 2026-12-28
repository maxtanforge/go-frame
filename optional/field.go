// Package optional provides presence-aware JSON request fields.
package optional

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

// Field distinguishes omitted, null and supplied JSON request properties.
// Decode each request into a fresh DTO: omitted properties are never visited
// by encoding/json. Field is an input type, not an output or persistence type.
type Field[T any] struct {
	Present bool
	Null    bool
	Value   T
}

// ValueOr returns fallback only for an omitted field. An explicit null
// retains the decoded zero value. Check Null separately when clearing data.
func (f Field[T]) ValueOr(fallback T) T {
	if !f.Present {
		return fallback
	}
	return f.Value
}

// ValuePtr returns a pointer to a shallow copy of a supplied, non-null value.
// Omission and null both return nil. Check Null separately to request a clear.
func (f Field[T]) ValuePtr() *T {
	if !f.Present || f.Null {
		return nil
	}
	value := f.Value
	return &value
}

// MarshalJSON rejects use of request presence fields in a response. Map the
// field to an explicit response value instead; input values are never disclosed.
func (Field[T]) MarshalJSON() ([]byte, error) {
	return nil, errors.New("optional: request field cannot be encoded as a response")
}

// UnmarshalJSON decodes exactly one value and rejects unknown struct fields.
// A failure resets the receiver so it cannot retain a successful prior value.
func (f *Field[T]) UnmarshalJSON(data []byte) error {
	*f = Field[T]{}
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		f.Present = true
		f.Null = true
		return nil
	}
	var value T
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&value); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err != nil {
			return err
		}
		return errors.New("optional: expected one JSON value")
	}
	f.Value = value
	f.Present = true
	return nil
}
