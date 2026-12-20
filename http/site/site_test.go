package site_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/http/site"
)

func TestDispatch(t *testing.T) {
	hits := 0
	api, err := router.NewDeclared(nil, router.DeclaredOptions{Routes: []router.Route{{Method: "GET", Path: "/ws/{id}", Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hits++; w.WriteHeader(101) })}}})
	if err != nil {
		t.Fatal(err)
	}
	h, err := site.New(site.Options{Prefixes: []string{"/api"}, API: api, Site: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("ETag", "site"); w.WriteHeader(308) })})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		m, p string
		code int
	}{
		{"GET", "/ws/1", 101}, {"POST", "/ws/1", 405}, {"GET", "/api", 404}, {"GET", "/api/missing", 404}, {"GET", "/api-1", 308}, {"GET", "/", 308}, {"HEAD", "/healthz", 503}, {"GET", "/api%2fmissing", 400}, {"GET", "/a/../api", 400}, {"GET", "/%61pi", 400}, {"GET", "//api", 400}, {"GET", "//", 400},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(tc.m, tc.p, nil))
		if w.Code != tc.code || (tc.code == 308) != (w.Header().Get("ETag") == "site") {
			t.Errorf("%s: %d %s", tc.p, w.Code, w.Body.String())
		}
	}
	if hits != 1 {
		t.Fatalf("%d API calls", hits)
	}
}
