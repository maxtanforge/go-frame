// Package site shares one HTTP listener between an API and a web application.
package site

import (
	"errors"
	"net/http"
	"path"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/maxtanforge/go-frame/internal/isnil"
)

// Options reserves whole API subtrees in addition to known routes.
// Match defaults to API.MatchesPath when supported by the supplied router.
type Options struct {
	API, Site http.Handler
	Prefixes  []string
	Match     func(path string) bool
}

func canonical(p string) bool {
	return strings.HasPrefix(p, "/") && !strings.Contains(p, "//") && utf8.ValidString(p) && !strings.ContainsAny(p, "\\%") && !strings.ContainsFunc(p, unicode.IsControl) && (p == "/" || path.Clean(p) == strings.TrimSuffix(p, "/"))
}

// New dispatches once, preserving the original request and ResponseWriter.
// Ambiguous paths are rejected before either handler can serve them.
func New(o Options) (http.Handler, error) {
	if isnil.Check(o.API) || isnil.Check(o.Site) {
		return nil, errors.New("site: API and site handlers are required")
	}
	prefixes := slices.Clone(o.Prefixes)
	for _, p := range prefixes {
		if !canonical(p) || strings.HasSuffix(p, "/") || strings.ContainsAny(p, "?# ") {
			return nil, errors.New("site: invalid API prefix")
		}
	}
	if o.Match == nil {
		if m, ok := o.API.(interface{ MatchesPath(string) bool }); ok {
			o.Match = m.MatchesPath
		}
	}
	if len(prefixes) == 0 && o.Match == nil {
		return nil, errors.New("site: missing API paths")
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if !canonical(p) || r.URL.RawPath != "" {
			http.Error(w, "bad path", http.StatusBadRequest)
			return
		}
		for _, prefix := range prefixes {
			if p == prefix || strings.HasPrefix(p, prefix+"/") {
				o.API.ServeHTTP(w, r)
				return
			}
		}
		if o.Match != nil && o.Match(p) {
			o.API.ServeHTTP(w, r)
			return
		}
		o.Site.ServeHTTP(w, r)
	}), nil
}
