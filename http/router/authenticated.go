package router

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"sort"

	"github.com/go-chi/chi/v5"
	"github.com/maxtanforge/go-frame/auth/http"
	"github.com/maxtanforge/go-frame/auth/principal"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/internal/isnil"
	"github.com/maxtanforge/go-frame/internal/requestmeta"
	operationhttp "github.com/maxtanforge/go-frame/telemetry/operation/http"
)

// Route declares one route and its authentication/operation metadata together.
// Public permits literal paths only. Handler remains ordinary net/http.
type Route struct {
	Method, Path string
	Handler      http.Handler
	Public       bool
	Operation    operationhttp.Metadata
	Middleware   []Middleware
	Labels       Labels
	Contract     *Contract
	Access       auth.AccessFunc
	RequireAuth  bool
}

// RoutePolicy is one catalog row: the declared endpoint with its resolved
// public flag and operation metadata.
type RoutePolicy struct {
	Method         string                 `json:"method"`
	Path           string                 `json:"path"`
	Public         bool                   `json:"public"`
	Operation      operationhttp.Metadata `json:"operation"`
	Labels         Labels                 `json:"labels,omitempty"`
	Contract       *Contract              `json:"contract,omitempty"`
	ResourceAccess bool                   `json:"resource_access,omitempty"`
	// Middleware lists effective named wrappers in execution order.
	Middleware []string `json:"middleware,omitempty"`
	Execution  []Step   `json:"execution,omitempty"`
}

// AuthenticatedOptions declares routes, the verifier and optional policies.
type AuthenticatedOptions struct {
	Router       Options
	Verifier     auth.Verifier
	Extract      func(*http.Request) (string, error)
	Authenticate auth.AuthenticateFunc
	Unauthorized func(error) (int, string)
	Check        func(context.Context, principal.Principal) error
	Routes       []Route
	// Middleware supplies named application wrappers for the fixed route phases.
	Middleware []Middleware
	// Groups add explicitly pathed routes with group-level middleware.
	Groups []Group
	// PublicEndpoints is for explicitly exposing built-in health or other
	// registered routes. Duplicates with Route.Public are rejected.
	PublicEndpoints []auth.Endpoint
	Operations      *operationhttp.Recorder
}

// Authenticated wraps chi without replacing it. Add routes only before serving.
// New method/path pairs added afterwards remain protected and are not in the
// startup catalog. Do not overwrite declared routes or mutate routes while serving.
type Authenticated Declared

// Policies returns an independent snapshot of the startup catalog, sorted by
// path then method. Routes added later are not included.
func (r *Authenticated) Policies() []RoutePolicy {
	return (*Declared)(r).Policies()
}

// NewAuthenticated compiles a fixed public policy; empty means all protected.
// It includes New's trace, logging, recovery, deadlines and health endpoints.
func NewAuthenticated(lg *slog.Logger, o AuthenticatedOptions) (*Authenticated, error) {
	r, err := newDeclared(lg, DeclaredOptions{
		Router: o.Router, Routes: o.Routes, Groups: o.Groups,
		Middleware: o.Middleware, Operations: o.Operations,
	}, &o)
	return (*Authenticated)(r), err
}

// DeclaredOptions configures a router without framework authentication.
// All endpoints are public. Use NewAuthenticated for protected routes.
type DeclaredOptions struct {
	Router     Options
	Routes     []Route
	Groups     []Group
	Middleware []Middleware
	Operations *operationhttp.Recorder
}

// Declared is a chi router with a startup catalog and no authentication guard.
type Declared struct {
	chi.Router
	policies []RoutePolicy
	methods  []string
}

// Policies returns independent startup snapshots sorted by path and method.
func (r *Declared) Policies() []RoutePolicy {
	policies := slices.Clone(r.policies)
	for i := range policies {
		policies[i] = policies[i].clone()
	}
	return policies
}

// NewDeclared compiles routes, metadata and middleware without authentication.
// Route.Public has no effect here. AuthenticatedPhase is rejected.
func NewDeclared(lg *slog.Logger, o DeclaredOptions) (*Declared, error) {
	return newDeclared(lg, o, nil)
}

func newDeclared(lg *slog.Logger, o DeclaredOptions, security *AuthenticatedOptions) (result *Declared, err error) {
	if lg == nil {
		lg = slog.Default()
	}
	// chi rejects invalid pattern declarations with panic. Convert construction
	// mistakes to a safe startup error, never an accidentally unprotected router.
	defer func() {
		if cause := recover(); cause != nil {
			result = nil
			if causeErr, ok := cause.(error); ok {
				err = causeErr
			} else {
				err = errors.New("router: invalid route declaration")
			}
		}
	}()
	app, declarations, err := o.resolve()
	if err != nil {
		return nil, err
	}
	application, err := orderMiddleware(app, security != nil)
	if err != nil {
		return nil, err
	}
	plans := make(map[auth.Endpoint]middlewarePlan, len(declarations))
	catalog := map[auth.Endpoint]RoutePolicy{}
	if !o.Router.DisableHealthMount {
		for _, p := range []string{"/healthz", "/readyz"} {
			for _, m := range []string{"GET", "HEAD"} {
				catalog[auth.Endpoint{Method: m, Path: p}] = RoutePolicy{Method: m, Path: p, Operation: operationhttp.Metadata{Route: p}, Middleware: application.names(), Execution: application.steps()}
			}
		}
	}
	required := map[auth.Endpoint]bool{}
	access := map[auth.Endpoint]auth.AccessFunc{}
	operations := map[string]bool{}
	var public []auth.Endpoint
	if security != nil {
		public = slices.Clone(security.PublicEndpoints)
	}
	for _, route := range declarations {
		e := auth.Endpoint{Method: route.Method, Path: route.Path}
		if _, exists := catalog[e]; exists {
			return nil, routeError(route, errors.New("duplicate route declaration"))
		}
		if security == nil && (route.RequireAuth || route.Access != nil) {
			return nil, routeError(route, errors.New("router: endpoint requires authenticated router"))
		}
		required[e] = route.RequireAuth
		if route.Access != nil {
			access[e] = route.Access
		}
		if c := route.Contract; c != nil && c.OperationID != "" {
			if operations[c.OperationID] {
				return nil, routeError(route, errors.New("router: duplicate operation ID"))
			}
			operations[c.OperationID] = true
		}
		m := route.Operation.Clone()
		m.Route = route.Path
		plan, err := orderMiddleware(slices.Concat(app, route.Middleware), security != nil)
		if err != nil {
			return nil, routeError(route, err)
		}
		plans[e] = plan
		catalog[e] = RoutePolicy{Method: e.Method, Path: e.Path, Operation: m, Labels: route.Labels, Contract: route.Contract.clone(), ResourceAccess: route.Access != nil, Middleware: plan.names(), Execution: plan.steps()}
		if security != nil && route.Public {
			public = append(public, e)
		}
	}
	seenPublic := make(map[auth.Endpoint]bool, len(public))
	for _, e := range public {
		if err := validatePublicEndpoint(e); err != nil {
			return nil, routeError(Route{Method: e.Method, Path: e.Path}, err)
		}
		if seenPublic[e] {
			return nil, routeError(Route{Method: e.Method, Path: e.Path}, errors.New("duplicate public endpoint"))
		}
		if required[e] {
			return nil, routeError(Route{Method: e.Method, Path: e.Path}, errors.New("required route cannot be public"))
		}
		if access[e] != nil {
			return nil, errors.New("router: resource access cannot be public")
		}
		seenPublic[e] = true
		if _, exists := catalog[e]; !exists {
			return nil, routeError(Route{Method: e.Method, Path: e.Path}, errors.New("public endpoint is not registered"))
		}
	}
	var guard *auth.Auth
	if security != nil {
		guard, err = auth.New(security.Verifier, auth.Options{PublicEndpoints: public, Check: security.Check, Extract: security.Extract, Authenticate: security.Authenticate, Unauthorized: security.Unauthorized})
		if err != nil {
			return nil, err
		}
	}
	policies := make([]RoutePolicy, 0, len(catalog))
	for e, p := range catalog {
		p.Public = guard == nil || seenPublic[e]
		catalog[e] = p
		policies = append(policies, p)
	}
	sort.Slice(policies, func(i, j int) bool {
		if policies[i].Path != policies[j].Path {
			return policies[i].Path < policies[j].Path
		}
		return policies[i].Method < policies[j].Method
	})
	var routes chi.Router
	gate := func(next http.Handler) http.Handler {
		next = protectDispatch(next)
		var require func(http.Handler) http.Handler
		secured := next
		if guard != nil {
			require = guard.Require
			secured = require(next)
		}
		fallback, err := wrapGate(next, application, application[BeforeHandler], require)
		if err != nil {
			panic(err)
		}
		type preparedRoute struct {
			handler http.Handler
			policy  *RoutePolicy
		}
		prepared := make(map[auth.Endpoint]preparedRoute, len(catalog))
		build := func(endpoint auth.Endpoint, policy *RoutePolicy) (http.Handler, error) {
			plan, declared := plans[endpoint]
			if !declared {
				plan = application
			}
			// Declared routes install BeforeHandler at the actual route handler.
			before := plan[BeforeHandler]
			if declared {
				before = nil
			}
			authorize := require
			if guard != nil {
				authorize = guard.EndpointMiddleware(endpoint)
				if fn := access[endpoint]; fn != nil {
					authorize = auth.Resource(endpoint, fn)
				}
			}
			handler, err := wrapGate(next, plan, before, authorize)
			if err != nil {
				return nil, err
			}
			handler = operationhttp.With(policy.Operation)(handler)
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if c := policy.Contract; c != nil {
					requestmeta.PublishOperation(r.Context(), requestmeta.OperationInfo{
						ID: c.OperationID, Module: c.Module, Version: c.Version,
						QuietSuccess: c.AccessLog.QuietSuccess, SlowThreshold: c.AccessLog.SlowThreshold,
					})
				}
				handler.ServeHTTP(w, r)
			}), nil
		}
		for endpoint, policy := range catalog {
			handler, err := build(endpoint, &policy)
			if err != nil {
				panic(routeError(Route{Method: endpoint.Method, Path: endpoint.Path}, err))
			}
			prepared[endpoint] = preparedRoute{handler: handler, policy: &policy}
		}
		fallbackNames := application.names()
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			target := requestTarget{query: r.URL.RawQuery, method: r.Method, path: r.URL.Path, rawPath: r.URL.RawPath}
			rc := chi.RouteContext(r.Context())
			if rc != nil {
				target.routePath = rc.RoutePath
			}
			probe := chi.NewRouteContext()
			routePath := r.URL.RawPath
			if routePath == "" {
				routePath = r.URL.Path
			}
			// chi changes RoutePath at each mount while preserving the full URL.
			if target.routePath != "" {
				routePath = target.routePath
			}
			if routes.Match(probe, r.Method, routePath) {
				endpoint := auth.Endpoint{Method: r.Method, Path: probe.RoutePattern()}
				// Keep the local template for policy lookup. Completion observers use
				// chi's joined mount and endpoint templates, even before dispatch.
				depth := 0
				route := endpoint.Path
				if rc != nil && len(rc.RoutePatterns) > 0 {
					depth = len(rc.RoutePatterns)
					probe.RoutePatterns = append(slices.Clone(rc.RoutePatterns), probe.RoutePatterns...)
					route = probe.RoutePattern()
				}
				requestmeta.PublishRoute(r.Context(), route, depth)
				if len(probe.URLParams.Keys) != 0 {
					requestmeta.PublishParams(r.Context(), probe.URLParams.Keys, probe.URLParams.Values)
				}
				if entry, ok := prepared[endpoint]; ok {
					entry.handler.ServeHTTP(w, target.attach(r, entry.policy))
					return
				}
				m := operationhttp.Metadata{Route: endpoint.Path}
				policy := RoutePolicy{Method: endpoint.Method, Path: endpoint.Path, Operation: m, Public: guard == nil, Middleware: fallbackNames, Execution: application.steps()}
				operationhttp.With(m)(fallback).ServeHTTP(w, target.attach(r, &policy))
				return
			}
			secured.ServeHTTP(w, target.attach(r, nil))
		})
	}
	opts := o.Router
	opts.Middleware = nil
	if o.Operations != nil {
		opts.Middleware = append(opts.Middleware, o.Operations.Middleware)
	}
	opts.Middleware = append(opts.Middleware, gate)
	for _, wrapper := range o.Router.Middleware {
		if wrapper == nil {
			return nil, errors.New("router: nil middleware")
		}
		opts.Middleware = append(opts.Middleware, func(next http.Handler) http.Handler {
			wrapped := wrapper(protectDispatch(next))
			if isnil.Check(wrapped) {
				panic(errors.New("router: application middleware returned nil handler"))
			}
			return wrapped
		})
	}
	routes = New(lg, opts)
	for _, route := range declarations {
		route.Handler = protectDeclared(route.Handler, route.Method, route.Path)
		route.Handler, err = wrapMiddleware(route.Handler, plans[auth.Endpoint{Method: route.Method, Path: route.Path}][BeforeHandler])
		if err != nil {
			return nil, routeError(route, err)
		}
		if err := mountRoute(routes, route); err != nil {
			return nil, err
		}
	}
	// chi builds its middleware chain when the first endpoint is mounted.
	// Gate failures panic so they reach the constructor's recovery boundary, or
	// abort a later first registration if this router initially has no endpoints.
	if err := validateMountedRoutes(routes, declarations); err != nil {
		return nil, err
	}
	if guard != nil && !o.Router.DisableHealthMount {
		var protected []string
		for _, path := range []string{"/healthz", "/readyz"} {
			for _, method := range []string{http.MethodGet, http.MethodHead} {
				if !seenPublic[auth.Endpoint{Method: method, Path: path}] {
					protected = append(protected, method+" "+path)
				}
			}
		}
		if len(protected) > 0 {
			lg.Warn("built-in health endpoints require authentication", "endpoints", protected, "configuration", "declare PublicEndpoints for unauthenticated probes or set DisableHealthMount")
		}
	}
	var methods []string
	for _, policy := range policies {
		if !slices.Contains(methods, policy.Method) {
			methods = append(methods, policy.Method)
		}
	}
	return &Declared{Router: routes, policies: policies, methods: methods}, nil
}

func wrapGate(next http.Handler, plan middlewarePlan, before []Middleware, authorize func(http.Handler) http.Handler) (http.Handler, error) {
	handler, err := wrapMiddleware(next, before)
	if err != nil {
		return nil, err
	}
	handler, err = wrapMiddleware(handler, plan[AuthenticatedPhase])
	if err != nil {
		return nil, err
	}
	if authorize != nil {
		handler = protectTarget(authorize(handler))
	}
	handler, err = wrapMiddleware(handler, plan[Matched])
	if err != nil {
		return nil, err
	}
	return wrapMiddleware(respond.Recoverer(handler), plan[Response])
}

// MatchesPath consults chi for any declared method, including probes. No middleware runs.
func (r *Declared) MatchesPath(path string) bool {
	probe := chi.NewRouteContext()
	for _, method := range r.methods {
		if r.Match(probe, method, path) {
			return true
		}
		probe.Reset()
	}
	return false
}

// MatchesPath classifies a path without authenticating or dispatching a request.
func (r *Authenticated) MatchesPath(path string) bool { return (*Declared)(r).MatchesPath(path) }
