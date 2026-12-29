// Package bizerror declares protocol-independent business sentinels.
// Each declaration has its own identity, even with identical text.
package bizerror

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ErrInvalid means a declaration is not suitable for public mapping.
var ErrInvalid = errors.New("bizerror: invalid declaration")

// Error pairs a stable symbolic code with a static public message.
// Compare the original sentinel with errors.Is, never by code or text.
type Error struct{ code, message string }

// New declares a sentinel. Use constant, reviewed strings, never request data.
// Validate declarations when assembling public mappings.
func New(code, message string) *Error { return &Error{code: code, message: message} }

// Code identifies the business condition independently of any transport.
func (e *Error) Code() string {
	if e == nil {
		return ""
	}
	return e.code
}

// Message returns the declared public text without any wrapped cause.
func (e *Error) Message() string {
	if e == nil {
		return ""
	}
	return e.message
}

// Error returns the diagnostic code.
func (e *Error) Error() string { return e.Code() }

// Validate checks a lowercase ASCII identifier and a nonblank, single-line
// UTF-8 message. It cannot verify that the contents are safe to publish.
func (e *Error) Validate() error {
	if e == nil || len(e.code) == 0 || len(e.code) > 64 || len(e.message) > 1024 || !utf8.ValidString(e.message) || strings.TrimSpace(e.message) == "" || strings.IndexFunc(e.message, unicode.IsControl) >= 0 {
		return ErrInvalid
	}
	for i, c := range e.code {
		if c >= 'a' && c <= 'z' || i > 0 && (c == '_' || c >= '0' && c <= '9') {
			continue
		}
		return ErrInvalid
	}
	return nil
}
