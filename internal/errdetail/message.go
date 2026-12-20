// Package errdetail implements shared error diagnostics.
package errdetail

import "strings"

// Message bounds diagnostic text, including errors provided by application code.
func Message(err error) (out string) {
	defer func() {
		if recover() != nil {
			out = "error formatting failed"
		}
	}()
	const limit = 2048
	s := err.Error()
	if len(s) > limit {
		s = s[:limit]
	}
	return strings.ToValidUTF8(s, "?")
}
