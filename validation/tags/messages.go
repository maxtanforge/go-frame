package tags

import (
	"strings"

	"github.com/maxtanforge/go-frame/validation"
)

// Only wildcard keys opt into substitution. Literal field overrides, msg and
// decoder messages keep their previous meaning. No request data is available.
func validTemplate(name, text string) bool {
	switch name {
	case "min", "max", "len", "gt", "gte", "lt", "lte", "bytesmax", "utf16max":
		text = strings.ReplaceAll(text, "{param}", "")
	case "present", "required", "email", "uuid", "oneof", "enum", "unique":
	default:
		return false
	}
	return !strings.ContainsAny(strings.ReplaceAll(text, "{label}", ""), "{}")
}

func (p *Prepared) prepareMessages(rules []rule, label string) error {
	if len(p.options.Messages) == 0 {
		return nil
	}
	for i := range rules {
		r := &rules[i]
		if pattern := p.options.Messages["*."+r.name]; pattern != "" {
			r.message = strings.NewReplacer("{label}", label, "{param}", r.param).Replace(pattern)
			if !validation.ValidIssue(validation.Issue{Code: "validation", Message: r.message}) || strings.TrimSpace(r.message) == "" {
				return validation.ErrSchema
			}
		}
		if len(r.children) > 0 {
			if err := p.prepareMessages(r.children, label); err != nil {
				return err
			}
		}
	}
	return nil
}
