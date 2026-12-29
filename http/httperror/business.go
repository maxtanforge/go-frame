package httperror

import (
	"fmt"

	"github.com/maxtanforge/go-frame/bizerror"
)

// NewBusinessMapper exposes only the declared business sentinels under one
// HTTP status. The envelope code is the status. Symbolic codes stay internal.
// Use NewMapper for protocols with independently assigned numeric codes.
func NewBusinessMapper(status int, targets ...*bizerror.Error) (*Mapper, error) {
	seen := make(map[string]bool, len(targets))
	rules := make([]Rule, len(targets))
	for i, target := range targets {
		if err := target.Validate(); err != nil {
			return nil, fmt.Errorf("httperror: business rule %d: %w", i, err)
		}
		if seen[target.Code()] {
			return nil, fmt.Errorf("httperror: duplicate business code at rule %d", i)
		}
		seen[target.Code()] = true
		rules[i] = Rule{Target: target, Status: status, Message: target.Message()}
	}
	return NewStatusMapper(rules...)
}
