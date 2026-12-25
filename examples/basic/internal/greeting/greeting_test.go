package greeting

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/maxtanforge/go-frame/http/router"
)

func TestFeatureThroughFramework(t *testing.T) {
	group, err := Routes(Service{Prefix: "Hello"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := router.NewDeclared(nil, router.DeclaredOptions{Groups: []router.Group{group}})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Policies()) == 0 {
		t.Fatal("catalog is empty")
	}
	for _, tc := range []struct {
		body     string
		status   int
		contains string
	}{
		{`{"name":"Ada"}`, 200, `"message":"Hello, Ada"`},
		{`{"name":" "}`, 400, `"success":false`},
		{`{"name":"Ada","admin":true}`, 200, `"message":"Hello, Ada"`},
	} {
		req := httptest.NewRequest("POST", "/greetings", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.contains) {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
		if w.Header().Get("x-trace-id") == "" {
			t.Fatal("missing trace")
		}
	}
}
