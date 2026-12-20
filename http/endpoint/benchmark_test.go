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

func BenchmarkQueryHandler(b *testing.B) {
	fn := func(_ context.Context, in *pageDTO) (*int64, error) {
		w, err := in.Window()
		offset := w.Offset()
		return &offset, err
	}
	direct, err := binding.Query(fn)
	require.NoError(b, err)
	g := endpoint.NewGroup("/api")
	require.NoError(b, g.Bind(fn))
	group, err := g.Build()
	require.NoError(b, err)
	for _, tc := range []struct {
		name    string
		handler http.Handler
	}{{"Binding", direct}, {"Meta", group.Routes[0].Handler}} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				w := httptest.NewRecorder()
				tc.handler.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/list?current=3&size=20", nil))
				if w.Code != 200 {
					b.Fatal(w.Body.String())
				}
			}
		})
	}
}
