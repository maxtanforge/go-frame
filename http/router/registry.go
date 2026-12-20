package router

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"unicode/utf8"
)

// Labels holds application-defined static labels. The router attaches no
// authentication, logging or other behavior to their values.
type Labels map[string]string

// Label looks up a single label without copying the entire matched policy.
// An explicitly empty value is distinct from an absent label.
func Label(ctx context.Context, key string) (string, bool) {
	if ctx == nil {
		return "", false
	}
	policy, _ := ctx.Value(policyKey{}).(RoutePolicy)
	value, ok := policy.Labels[key]
	return value, ok
}

func (p RoutePolicy) clone() RoutePolicy {
	p.Operation = p.Operation.Clone()
	p.Labels = maps.Clone(p.Labels)
	p.Contract = p.Contract.clone()
	p.Middleware = slices.Clone(p.Middleware)
	p.Execution = slices.Clone(p.Execution)
	return p
}

func (m Labels) validate() error {
	if len(m) > 64 {
		return errors.New("router: too many route metadata keys")
	}
	for key, value := range m {
		if !validMiddlewareName(key) || !utf8.ValidString(value) || len(value) > 1024 {
			return errors.New("router: invalid route metadata key or value")
		}
	}
	return nil
}

func mergeLabels(defaults, overrides Labels) Labels {
	if len(defaults) == 0 {
		return maps.Clone(overrides)
	}
	result := maps.Clone(defaults)
	maps.Copy(result, overrides)
	return result
}

func (o DeclaredOptions) resolve() ([]Middleware, []Route, error) {
	if len(o.Routes) > 4096 || len(o.Groups) > 4096 {
		return nil, nil, errors.New("router: too many routes")
	}
	app := scoped(o.Middleware, "application")
	routes := make([]Route, 0, len(o.Routes))
	add := func(route Route, defaults Labels, group []Middleware) error {
		route.Middleware = slices.Concat(group, scoped(route.Middleware, "route"))
		route.Labels = mergeLabels(defaults, route.Labels)
		if err := validateRoute(route); err != nil {
			return routeError(route, err)
		}
		routes = append(routes, route)
		return nil
	}
	for _, route := range o.Routes {
		if err := add(route, nil, nil); err != nil {
			return nil, nil, err
		}
	}
	names := map[string]bool{}
	for _, group := range o.Groups {
		if names[group.Name] {
			return nil, nil, fmt.Errorf("router: duplicate route group %q", group.Name)
		}
		if !validMiddlewareName(group.Name) || len(routes)+len(group.Routes) > 4096 {
			return nil, nil, errors.New("router: invalid route group")
		}
		names[group.Name] = true
		if err := group.Labels.validate(); err != nil {
			return nil, nil, fmt.Errorf("router: group %q: %w", group.Name, err)
		}
		entries := scoped(group.Middleware, "group")
		for _, route := range group.Routes {
			if err := add(route, group.Labels, entries); err != nil {
				return nil, nil, err
			}
		}
	}
	return app, routes, nil
}

type middlewarePlan map[Phase][]Middleware

func (plan middlewarePlan) names() []string {
	var names []string
	for _, phase := range []Phase{Response, Matched, AuthenticatedPhase, BeforeHandler} {
		for _, entry := range plan[phase] {
			names = append(names, entry.Name)
		}
	}
	return names
}

func scoped(entries []Middleware, scope string) []Middleware {
	result := cloneMiddleware(entries)
	for i := range result {
		if result[i].Scope == "" {
			result[i].Scope = scope
		}
	}
	return result
}

// Step describes a middleware in the order it enters the request.
type Step struct {
	Name  string `json:"name"`
	Scope string `json:"scope"`
	Phase string `json:"phase"`
}

func (plan middlewarePlan) steps() []Step {
	var steps []Step
	for _, v := range []struct {
		phase Phase
		name  string
	}{{Response, "response"}, {Matched, "matched"}, {AuthenticatedPhase, "authenticated"}, {BeforeHandler, "before_handler"}} {
		for _, entry := range plan[v.phase] {
			steps = append(steps, Step{Name: entry.Name, Scope: entry.Scope, Phase: v.name})
		}
	}
	return steps
}
