package endpoint

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"

	"github.com/maxtanforge/go-frame/http/binding"
	"github.com/maxtanforge/go-frame/http/httperror"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/internal/errdetail"
	"github.com/maxtanforge/go-frame/internal/isnil"
)

var metaType = reflect.TypeFor[router.Meta]()

func isMeta(f reflect.StructField) bool { return f.Anonymous && f.Type == metaType }
func marked(t reflect.Type) bool {
	for i := 0; i < t.NumIn(); i++ {
		typ := t.In(i)
		if typ.Kind() == reflect.Pointer {
			typ = typ.Elem()
		}
		if typ.Kind() == reflect.Struct {
			for j := 0; j < typ.NumField(); j++ {
				if isMeta(typ.Field(j)) {
					return true
				}
			}
		}
	}
	return false
}

func (g *Group) compile(m reflect.Value) (router.Route, error) {
	var r router.Route
	t := m.Type()
	upload := g.upload
	argc := 2
	if upload != nil {
		if t.NumIn() != 3 || t.In(2) != reflect.TypeFor[[]binding.StagedFile]() {
			return r, errors.New("endpoint: multipart requires a third []binding.StagedFile argument")
		}
		argc = 3
	}
	if t.NumIn() != argc || t.IsVariadic() || t.In(0) != reflect.TypeFor[context.Context]() || t.In(1).Kind() != reflect.Pointer || t.In(1).Elem().Kind() != reflect.Struct || t.NumOut() < 1 || t.NumOut() > 2 || t.Out(t.NumOut()-1) != reflect.TypeFor[error]() {
		return r, errors.New("want func(context.Context,*Request) (T,error) or error")
	}
	dto := t.In(1).Elem()
	var tag reflect.StructTag
	for i := 0; i < dto.NumField(); i++ {
		if f := dto.Field(i); isMeta(f) {
			tag = f.Tag
		}
	}
	r.Method = strings.ToUpper(tag.Get("method"))
	local := tag.Get("path")
	if r.Method == "" || !validPath(local) {
		return r, errors.New("invalid Meta method or path")
	}
	version := g.version
	if v := tag.Get("version"); v != "" {
		if v == "-" {
			version = ""
		} else if versionRE.MatchString(v) {
			version = v
		} else {
			return r, errors.New("invalid version")
		}
	}
	r.Path = g.prefix
	if version != "" {
		r.Path += "/" + version
	}
	r.Path += local
	r.Labels = maps.Clone(g.labels)
	r.Middleware = slices.Clone(g.middleware)
	r.Public = g.public
	r.RequireAuth = g.required
	r.Access = g.access
	c := &router.Contract{AccessLog: g.accessLog, RequestType: dto, Module: g.module, Version: version, OperationID: tag.Get("operationId"), Summary: tag.Get("summary"), Status: 200}
	if len(c.Module) > 128 || strings.ContainsFunc(c.Module, unicode.IsControl) {
		return r, errors.New("invalid module")
	}
	for _, s := range strings.Split(tag.Get("tags"), ",") {
		if s = strings.TrimSpace(s); s != "" {
			if len(c.Tags) >= 32 || len(s) > 128 || strings.ContainsFunc(s, unicode.IsControl) {
				return r, errors.New("invalid Meta tags")
			}
			c.Tags = append(c.Tags, s)
		}
	}
	r.Contract = c
	r.Operation = g.operation.Clone()
	if r.Operation.Action == "" {
		r.Operation.Action = c.OperationID
	}
	if r.Operation.Description == "" {
		r.Operation.Description = c.Summary
	}
	if t.NumOut() == 2 {
		result := t.Out(0)
		if result.Kind() == reflect.Func || result.Kind() == reflect.Chan || result.Kind() == reflect.UnsafePointer {
			return r, errors.New("unsupported handler result")
		}
		if result == reflect.TypeFor[*respond.File]() || result == reflect.TypeFor[*respond.GeneratedFile]() {
			return r, errors.New("download handler must return (respond.File, error) or (respond.GeneratedFile, error)")
		}
		c.ResponseType = result
		c.Response = result.String()
		c.File = result == reflect.TypeFor[respond.File]() || result == reflect.TypeFor[respond.GeneratedFile]()
	}
	if status := tag.Get("status"); status != "" && status != "200" {
		if status != "204" {
			return r, fmt.Errorf("unsupported status %q (want 200 or 204)", status)
		}
		if t.NumOut() != 1 {
			return r, errors.New("204 requires an error-only handler")
		}
		c.Status = 204
	}
	c.Envelope = !c.File && c.Status != 204
	d, err := prepare(dto, &r, g.options, upload)
	if err != nil {
		return r, err
	}
	file, generated, status := c.ResponseType == reflect.TypeFor[respond.File](), c.ResponseType == reflect.TypeFor[respond.GeneratedFile](), c.Status
	guarded := len(g.interceptors) > 0
	chain := Handler(func(ctx context.Context, in any) (any, error) {
		if isnil.Check(in) || reflect.TypeOf(in) != t.In(1) {
			return nil, respond.Failure(ctx, "contract", errors.New("endpoint: interceptor changed input type"))
		}
		if guarded {
			called, ok := ctx.Value(invocationKey{}).(*atomic.Bool)
			if !ok || called.Swap(true) {
				return nil, respond.Failure(ctx, "contract", errors.New("endpoint: missing or repeated invocation"))
			}
		}
		args := []reflect.Value{reflect.ValueOf(ctx), reflect.ValueOf(in)}
		if upload != nil {
			files, ok := ctx.Value(filesKey{}).([]binding.StagedFile)
			if !ok {
				return nil, respond.Failure(ctx, "contract", errors.New("endpoint: missing upload context"))
			}
			args = append(args, reflect.ValueOf(files))
		}
		out := m.Call(args)
		if e := out[len(out)-1]; !e.IsNil() {
			return nil, e.Interface().(error)
		}
		if len(out) == 1 {
			return nil, nil
		}
		value := out[0].Interface()
		if file {
			f := value.(respond.File)
			if isnil.Check(f.Body) {
				return nil, respond.Failure(ctx, "contract", errors.New("endpoint: nil file"))
			}
			owned, ok := ctx.Value(streamKey{}).(*streams)
			if !ok {
				return nil, respond.Failure(ctx, "contract", errors.Join(errors.New("endpoint: missing stream context"), f.Body.Close()))
			}
			f.Body = owned.track(f.Body)
			value = f
		}
		return value, nil
	})
	if len(g.interceptors) > 64 {
		return r, errors.New("too many interceptors")
	}
	for i := len(g.interceptors) - 1; i >= 0; i-- {
		chain = g.interceptors[i](chain)
		if chain == nil {
			return r, errors.New("nil interceptor handler")
		}
	}

	serve := func(w http.ResponseWriter, req *http.Request, form url.Values) (result any, err error) {
		input, e := d.decode(w, req, form)
		if e != nil {
			return nil, respond.Failure(req.Context(), "binding", e)
		}
		ctx := req.Context()
		if guarded {
			ctx = context.WithValue(ctx, invocationKey{}, new(atomic.Bool))
		}
		if file {
			owned := &streams{}
			ctx = context.WithValue(ctx, streamKey{}, owned)
			defer func() {
				for _, closeFn := range owned.close {
					if e := closeFn(); e != nil && !errors.Is(err, e) {
						if err == nil {
							err = respond.Failure(ctx, "stream", e)
						} else {
							err = errors.Join(err, e)
						}
					}
				}
			}()
		}
		result, err = chain(ctx, input)
		if err != nil {
			return nil, err
		}
		if t.NumOut() == 1 {
			if result != nil {
				return nil, respond.Failure(ctx, "contract", errors.New("endpoint: unexpected result"))
			}
			if status == http.StatusNoContent && errdetail.ContextError(ctx) == nil {
				w.WriteHeader(status)
			}
			return nil, nil
		}
		if result == nil {
			switch t.Out(0).Kind() {
			case reflect.Pointer, reflect.Interface, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan:
			default:
				return nil, respond.Failure(ctx, "contract", fmt.Errorf("endpoint: nil result for %s", t.Out(0)))
			}
		} else if !reflect.TypeOf(result).AssignableTo(t.Out(0)) {
			return nil, respond.Failure(ctx, "contract", fmt.Errorf("endpoint: expected %s result", t.Out(0)))
		}
		if generated {
			return nil, result.(respond.GeneratedFile).Send(w, req)
		}
		if file {
			return nil, respond.WriteFile(w, req, result.(respond.File))
		}
		return result, nil
	}
	r.Handler = respond.Adapter(func(w http.ResponseWriter, req *http.Request) (any, error) {
		if upload == nil {
			return serve(w, req, nil)
		}
		staged := false
		result, err := binding.WithStagedForm(w, req, upload.dir, upload.limits, func(ctx context.Context, fields url.Values, files []binding.StagedFile) (any, error) {
			staged = true
			for _, name := range upload.limits.FileFields {
				if _, exists := fields[name]; exists {
					return nil, respond.Failure(ctx, "binding", &httperror.Error{Status: 400, Message: "文件字段格式不正确"})
				}
			}
			return serve(w, req.WithContext(context.WithValue(ctx, filesKey{}, files)), fields)
		})
		if err != nil && !staged {
			return nil, respond.Failure(req.Context(), "binding", err)
		}
		return result, err
	})
	return r, nil
}

type filesKey struct{}
type invocationKey struct{}
type streamKey struct{}
type streams struct{ close []func() error }
type stream struct {
	io.Reader
	close func() error
}

func (s stream) Close() error { return s.close() }
func (s *streams) track(r io.ReadCloser) io.ReadCloser {
	closeFn := sync.OnceValue(r.Close)
	s.close = append(s.close, closeFn)
	return stream{r, closeFn}
}
