package app

import (
	"context"
	"fmt"
)

// Module associates a declaration step with lifecycle hooks. Register may only
// configure a fresh, caller-owned builder; it must not start or acquire resources.
type Module struct {
	Hook     Hook
	Register func() error
}

// RegisterModules validates the entire dependency graph before registration.
// Pass the returned hooks to app.New. On failure discard the unfinished builder.
// Resources belong to Start and Stop so startup rollback stays under App control.
func RegisterModules(modules ...Module) ([]Hook, error) {
	hooks := make([]Hook, len(modules))
	registrations := make(map[string]func() error, len(modules))
	for i, m := range modules {
		h := m.Hook
		if m.Register != nil {
			registrations[h.Name] = m.Register
			if h.Start == nil && h.Stop == nil {
				h.Start = func(context.Context) error { return nil }
			}
		}
		hooks[i] = h
	}
	ordered, err := compileHooks(hooks)
	if err != nil {
		return nil, err
	}
	for _, h := range ordered {
		if fn := registrations[h.Name]; fn != nil {
			if err := runSafely(fn); err != nil {
				return nil, fmt.Errorf("app: register module %s: %w", h.Name, err)
			}
		}
	}
	return ordered, nil
}
