package httperror

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/maxtanforge/go-frame/internal/isnil"
)

// Rule maps a stable domain sentinel to a public response. Only Message may
// contain public text. Code defaults to Status when omitted.
type Rule struct {
	Target  error  `json:"-"`
	Status  int    `json:"status"`
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Mapper holds validated rules in match order and is safe for concurrent use.
// Targets must be immutable, comparable sentinels suitable for errors.Is.
type Mapper struct {
	rules []Rule
}

// NewMapper snapshots rules at startup. Targets and (status, code) pairs
// must be unique. Diagnostics only identify the position of a bad rule.
func NewMapper(rules ...Rule) (*Mapper, error) {
	return newMapper(false, rules)
}

// NewStatusMapper is for protocols where the response code always equals
// the HTTP status. Several distinct sentinels may share a status. Code must
// be zero or equal to Status. Message selection follows declaration order.
func NewStatusMapper(rules ...Rule) (*Mapper, error) {
	return newMapper(true, rules)
}

func newMapper(statusOnly bool, rules []Rule) (*Mapper, error) {
	if len(rules) == 0 {
		return nil, errors.New("httperror: at least one rule required")
	}
	rules = slices.Clone(rules)
	targets := make(map[error]bool, len(rules))
	codes := make(map[[2]int]bool, len(rules))
	for i := range rules {
		r := &rules[i]
		if isnil.Check(r.Target) || !reflect.ValueOf(r.Target).Comparable() || protected(r.Target) {
			return nil, fmt.Errorf("httperror: invalid target at rule %d", i)
		}
		if r.Status < 400 || r.Status > 599 || r.Code < 0 || !utf8.ValidString(r.Message) || strings.TrimSpace(r.Message) == "" {
			return nil, fmt.Errorf("httperror: invalid response at rule %d", i)
		}
		if r.Code == 0 {
			r.Code = r.Status
		}
		if statusOnly && r.Code != r.Status {
			return nil, fmt.Errorf("httperror: code must match status at rule %d", i)
		}
		key := [2]int{r.Status, r.Code}
		if targets[r.Target] || !statusOnly && codes[key] {
			return nil, fmt.Errorf("httperror: duplicate target or response code at rule %d", i)
		}
		targets[r.Target], codes[key] = true, true
	}
	return &Mapper{rules: rules}, nil
}

func protected(err error) bool {
	var public *Error
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.As(err, &public)
}

// MapError implements the MapError callback for respond and binding. The
// first match wins and retains the entire original error chain for diagnostics.
func (m *Mapper) MapError(err error) error {
	if m == nil || err == nil || protected(err) {
		return err
	}
	for _, rule := range m.rules {
		if errors.Is(err, rule.Target) {
			return &Error{Status: rule.Status, Code: rule.Code, Message: rule.Message, Err: err}
		}
	}
	return err
}

// Rules returns a copy in match order, with default codes resolved.
// Targets retain their identity and must stay private.
func (m *Mapper) Rules() []Rule {
	if m == nil {
		return nil
	}
	return slices.Clone(m.rules)
}
