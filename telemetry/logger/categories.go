package logger

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"strings"
)

func checkOutputs(o RuntimeOptions) error {
	if o.AccessFile == nil && o.OperationFile == nil {
		return nil
	}
	if o.File == nil {
		return errors.New("logger: category files require a main file")
	}
	var paths []string
	for _, f := range []*FileOptions{o.File, o.AccessFile, o.OperationFile} {
		if f == nil {
			continue
		}
		path, err := filepath.Abs(f.Path)
		if err != nil {
			return err
		}
		for _, other := range paths {
			a, ea := os.Stat(path)
			b, eb := os.Stat(other)
			if strings.EqualFold(path, other) || ea == nil && eb == nil && os.SameFile(a, b) {
				return errors.New("logger: duplicate output path")
			}
		}
		paths = append(paths, path)
	}
	return nil
}

// Classify before masking. Only the routing decision crosses the redaction
// boundary, so dropping kind does not change the destination.
type categoryKey struct{}
type classifiedHandler struct {
	slog.Handler
	kind    string
	grouped bool
}

func (h *classifiedHandler) classify(a slog.Attr) bool {
	if a.Key == "kind" && a.Value.Kind() == slog.KindString {
		h.kind = a.Value.String()
	}
	return true
}

func (h classifiedHandler) Handle(ctx context.Context, r slog.Record) error {
	if !h.grouped {
		r.Attrs(h.classify)
	}
	if h.kind == "access" || h.kind == "operation" {
		ctx = context.WithValue(ctx, categoryKey{}, h.kind)
	}
	return h.Handler.Handle(ctx, r)
}

func (h classifiedHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if !h.grouped {
		for _, a := range attrs {
			h.classify(a)
		}
	}
	h.Handler = h.Handler.WithAttrs(attrs)
	return h
}

func (h classifiedHandler) WithGroup(name string) slog.Handler {
	if name != "" {
		h.grouped = true
		h.Handler = h.Handler.WithGroup(name)
	}
	return h
}

type categoryHandler struct {
	slog.Handler
	targets map[string]slog.Handler
}

func (h categoryHandler) Handle(ctx context.Context, r slog.Record) error {
	kind, _ := ctx.Value(categoryKey{}).(string)
	if target := h.targets[kind]; target != nil {
		return target.Handle(ctx, r)
	}
	return h.Handler.Handle(ctx, r)
}
func (h categoryHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	h.targets = maps.Clone(h.targets)
	for k, v := range h.targets {
		h.targets[k] = v.WithAttrs(append([]slog.Attr(nil), attrs...))
	}
	h.Handler = h.Handler.WithAttrs(attrs)
	return h
}
func (h categoryHandler) WithGroup(group string) slog.Handler {
	if group == "" {
		return h
	}

	h.targets = maps.Clone(h.targets)
	for k, v := range h.targets {
		h.targets[k] = v.WithGroup(group)
	}
	h.Handler = h.Handler.WithGroup(group)
	return h
}
