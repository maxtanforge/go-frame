// Package endpoint assembles explicitly marked HTTP methods at startup.
package endpoint

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"unicode"

	auth "github.com/maxtanforge/go-frame/auth/http"
	"github.com/maxtanforge/go-frame/http/binding"
	"github.com/maxtanforge/go-frame/http/request"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/internal/isnil"
	"github.com/maxtanforge/go-frame/pagination"
	operationhttp "github.com/maxtanforge/go-frame/telemetry/operation/http"
)

// Handler processes one validated DTO and returns a response value.
type Handler func(context.Context, any) (any, error)

// Interceptor wraps a synchronous handler. Call next at most once.
type Interceptor func(Handler) Handler

type assembly struct {
	routes []router.Route
	err    error
}

// Group is a startup-only builder. Children share the route list, not middleware slices.
type Group struct {
	root                    *assembly
	operation               operationhttp.Metadata
	accessLog               router.RouteLog
	prefix, version, module string
	depth                   int
	middleware              []router.Middleware
	interceptors            []Interceptor
	labels                  router.Labels
	options                 binding.Options
	upload                  *multipartPolicy
	single                  *methodScope
	public, required        bool
	access                  auth.AccessFunc
}

// NewGroup creates a tree with default v1 at the last group boundary.
func NewGroup(prefix string) *Group {
	g := &Group{root: &assembly{}, version: "v1"}
	if prefix == "/" {
		prefix = ""
	}
	if prefix != "" && !validPath(prefix) {
		g.invalidate(errors.New("endpoint: invalid prefix"))
	}
	g.prefix = prefix
	return g
}
func (g *Group) invalidate(err error) {
	if g.root.err == nil {
		g.root.err = err
	}
}
func (g *Group) fail(err error) error { g.invalidate(err); return g.root.err }
func validPath(s string) bool {
	return strings.HasPrefix(s, "/") && path.Clean(s) == s && !strings.ContainsAny(s, "?#%\\") && !strings.ContainsFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) })
}

func (g *Group) child() *Group {
	v := *g
	v.depth++
	v.middleware = slices.Clone(g.middleware)
	v.interceptors = slices.Clone(g.interceptors)
	v.labels = maps.Clone(g.labels)
	return &v
}

// Group snapshots the current declarations. Configure parents before deriving children.
func (g *Group) Group(prefix string) *Group {
	v := g.child()
	if g.single != nil || prefix == "/" || !validPath(prefix) {
		g.invalidate(fmt.Errorf("endpoint: invalid group %q", prefix))
	}
	v.prefix += prefix
	return v
}

// Name sets the module display name.
func (g *Group) Name(name string) *Group { g.module = name; return g }

var versionRE = regexp.MustCompile("^v[0-9]+$")

// Version sets the default vN path segment.
func (g *Group) Version(s string) *Group {
	if !versionRE.MatchString(s) {
		g.invalidate(errors.New("endpoint: invalid version"))
	}
	g.version = s
	return g
}

// WithoutVersion omits the default version segment.
func (g *Group) WithoutVersion() *Group { g.version = ""; return g }

// Labels merges static route labels.
func (g *Group) Labels(labels router.Labels) *Group {
	if g.labels == nil {
		g.labels = router.Labels{}
	}
	maps.Copy(g.labels, labels)
	return g
}

// Binding overrides supplied options for subsequent routes. Unset limits and
// validation settings inherit from the group. Messages override individual keys.
func (g *Group) Binding(o binding.Options) *Group {
	if o.MapError != nil || o.PathParams != nil {
		g.invalidate(errors.New("endpoint: paths come from chi and errors from router.Options.Errors"))
	}
	o.Limits = o.Limits.WithDefaults(g.options.Limits)
	o.Validation = o.Validation.WithDefaults(g.options.Validation)
	g.options = o
	return g
}

// RejectUnknown rejects undeclared query, JSON and form keys without changing
// other binding settings. Use With().RejectUnknown() for a single method.
func (g *Group) RejectUnknown() *Group {
	g.options.Limits.IgnoreUnknown = false
	g.options.Limits.RejectUnknown = true
	return g
}

// Pagination applies a checked policy to subsequent routes and child groups.
func (g *Group) Pagination(p pagination.Policy) *Group {
	if err := p.Validate(); err != nil {
		g.invalidate(err)
	}
	g.options.Limits.Pagination = p
	return g
}

// Use adds HTTP wrappers immediately before binding.
func (g *Group) Use(fns ...func(http.Handler) http.Handler) *Group {
	return g.UseAt(router.BeforeHandler, fns...)
}

// UseAt adds HTTP wrappers in registration order at the given phase.
func (g *Group) UseAt(phase router.Phase, fns ...func(http.Handler) http.Handler) *Group {
	for _, fn := range fns {
		if fn == nil || phase < router.Matched || phase > router.Response {
			g.invalidate(errors.New("endpoint: invalid middleware"))
			break
		}
		name := fmt.Sprintf("endpoint.%d.%d.%d", g.depth, phase, len(g.middleware)+1)
		scope := "group"
		if g.single != nil {
			scope = "route"
		}
		g.middleware = append(g.middleware, router.Middleware{Scope: scope, Name: name, Phase: phase, Wrap: fn})
	}
	return g
}

// Intercept wraps the typed method after validation.
func (g *Group) Intercept(fns ...Interceptor) *Group {
	for _, fn := range fns {
		if fn == nil {
			g.invalidate(errors.New("endpoint: nil interceptor"))
		}
	}
	g.interceptors = append(g.interceptors, fns...)
	return g
}

// Descendants and value copies of a single-method policy share its one use.
type methodScope struct{ bound bool }

// With isolates a single method's policy from its siblings.
func (g *Group) With(fns ...func(http.Handler) http.Handler) *Group {
	v := g.child()
	if v.single == nil {
		v.single = &methodScope{}
	}
	return v.Use(fns...)
}

// AccessLog replaces the inherited access policy for subsequent routes.
// It never filters operation events or request observers.
func (g *Group) AccessLog(policy router.RouteLog) *Group {
	if policy.SlowThreshold < 0 {
		g.invalidate(errors.New("endpoint: negative slow threshold"))
	}
	g.accessLog = policy
	return g
}

// Operation sets explicit operation logging metadata for subsequent bindings.
// Missing action and description inherit the DTO operation ID and summary.
func (g *Group) Operation(m operationhttp.Metadata) *Group {
	if err := m.Validate(); err != nil {
		g.invalidate(err)
	}
	g.operation = m.Clone()
	return g
}

// Public creates a single-method public declaration.
func (g *Group) Public() *Group { v := g.With(); v.public = true; return v }

// RequireAuth requires an authenticated router for subsequent routes.
func (g *Group) RequireAuth() *Group { g.required = true; return g }

type multipartPolicy struct {
	dir    string
	limits request.MultipartOptions
}

// WithMultipart selects one method with a third []binding.StagedFile argument.
// The caller supplies a private staging directory. FileFields is an allowlist.
// The files are available only during the synchronous handler invocation.
func (g *Group) WithMultipart(dir string, limits request.MultipartOptions) *Group {
	v := g.With()
	if strings.TrimSpace(dir) == "" || g.upload != nil || len(limits.FileFields) == 0 || limits.Validate() != nil {
		g.invalidate(errors.New("endpoint: invalid multipart configuration"))
		return v
	}
	v.upload = &multipartPolicy{dir: dir, limits: limits.Clone()}
	return v
}

// WithAccess selects a single-method resource check.
func (g *Group) WithAccess(fn auth.AccessFunc) *Group {
	v := g.With()
	if fn == nil || g.access != nil {
		g.invalidate(errors.New("endpoint: invalid resource policy"))
	}
	v.access = fn
	return v
}

// BindMethods registers an explicit list of handler functions in order.
// Controller discovery is reserved for Bind. Any failure invalidates the tree.
func (g *Group) BindMethods(methods ...any) error {
	if len(methods) == 0 || (g.single != nil && len(methods) != 1) {
		return g.fail(errors.New("endpoint: expected methods matching the group scope"))
	}
	for i, m := range methods {
		if reflect.ValueOf(m).Kind() != reflect.Func {
			return g.fail(fmt.Errorf("endpoint: expected handler function at index %d", i))
		}
		if err := g.Bind(m); err != nil {
			return err
		}
	}
	return nil
}

// Bind accepts one bound method or a controller. Only explicit Meta methods
// are discovered. A failed registration invalidates the whole tree.
func (g *Group) Bind(h any) (err error) {
	if g.root.err != nil {
		return g.root.err
	}
	defer func() {
		if recover() != nil {
			err = g.fail(fmt.Errorf("endpoint: constructing %T in %s failed", h, g.prefix))
		}
	}()
	if isnil.Check(h) {
		return g.fail(errors.New("endpoint: nil handler"))
	}
	v := reflect.ValueOf(h)
	if v.Kind() == reflect.Func {
		return g.add("method", v)
	}
	if g.single != nil || v.Kind() != reflect.Pointer || v.Elem().Kind() != reflect.Struct {
		return g.fail(errors.New("endpoint: expected a bound method or controller pointer"))
	}
	old := len(g.root.routes)
	for i := 0; i < v.NumMethod(); i++ {
		m := v.Method(i)
		if !marked(m.Type()) {
			continue
		}
		if err = g.add(v.Type().Method(i).Name, m); err != nil {
			return err
		}
	}
	if len(g.root.routes) == old {
		return g.fail(fmt.Errorf("endpoint: %T has no declared methods", h))
	}
	return nil
}
func (g *Group) add(name string, m reflect.Value) error {
	if g.single != nil {
		if g.single.bound {
			return g.fail(errors.New("endpoint: single-method policy already bound"))
		}
		g.single.bound = true
	}
	if len(g.root.routes) >= 4096 {
		return g.fail(errors.New("endpoint: too many routes"))
	}
	r, err := g.compile(m)
	if err != nil {
		return g.fail(fmt.Errorf("endpoint: %s %s %s %s: %w", g.module, name, r.Method, r.Path, err))
	}
	g.root.routes = append(g.root.routes, r)
	return nil
}

// Build validates the full tree and returns its flattened router group.
func (g *Group) Build() (router.Group, error) {
	id := "root"
	if g.prefix != "" {
		id = strings.ReplaceAll(g.prefix[1:], "/", ".")
	}
	return g.BuildNamed(id)
}

var groupID = regexp.MustCompile("^[a-zA-Z0-9._-]{1,128}$")

// BuildNamed gives independently assembled modules a stable group ID even
// when their URL prefixes match. Name continues to set the display name.
func (g *Group) BuildNamed(id string) (router.Group, error) {
	if !groupID.MatchString(id) {
		return router.Group{}, errors.New("endpoint: invalid group ID")
	}
	if g.root.err != nil {
		return router.Group{}, g.root.err
	}
	if g.depth != 0 || len(g.root.routes) == 0 {
		return router.Group{}, errors.New("endpoint: build a nonempty root group")
	}
	ids := map[string]bool{}
	declarations := make([]router.Declaration, 0, len(g.root.routes))
	for _, r := range g.root.routes {
		if op := r.Contract.OperationID; op != "" {
			if ids[op] {
				return router.Group{}, fmt.Errorf("endpoint: duplicate operation ID %q", op)
			}
			ids[op] = true
		}
		h := r.Handler
		r.Handler = nil
		declarations = append(declarations, r.Bind(h, nil))
	}
	routes, err := router.Collect(id, declarations...)
	if err != nil {
		return router.Group{}, err
	}
	return router.Group{Name: id, Routes: routes}, nil
}
