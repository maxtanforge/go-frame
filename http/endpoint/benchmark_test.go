package endpoint_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/maxtanforge/go-frame/http/binding"
	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/stretchr/testify/require"
)

type queryCase struct {
	name    string
	handler http.Handler
}

func queryHandlers(t testing.TB) []queryCase {
	t.Helper()
	fn := func(_ context.Context, in *pageDTO) (*int64, error) {
		w, err := in.Window()
		offset := w.Offset()
		return &offset, err
	}
	direct, err := binding.Query(fn)
	require.NoError(t, err)
	g := endpoint.NewGroup("/api")
	require.NoError(t, g.Bind(fn))
	group, err := g.Build()
	require.NoError(t, err)
	return []queryCase{{"Binding", direct}, {"Meta", group.Routes[0].Handler}}
}

func (tc queryCase) serve(t testing.TB) {
	w := httptest.NewRecorder()
	tc.handler.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/list?current=3&size=20", nil))
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
}

func BenchmarkQueryHandler(b *testing.B) {
	for _, tc := range queryHandlers(b) {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				tc.serve(b)
			}
		})
	}
}
