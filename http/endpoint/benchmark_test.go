package endpoint_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"testing"

	"github.com/maxtanforge/go-frame/http/binding"
	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/validation"
	"github.com/maxtanforge/go-frame/validation/tags"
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

type batchRequest struct {
	Rows []validationItem `json:"rows" v:"min=1,max=100"`
}

func (q *batchRequest) Validate(c *validation.Context) {
	if !c.Valid("Rows") {
		return
	}
	for i := 1; i < len(q.Rows); i++ {
		if q.Rows[i].Name == q.Rows[i-1].Name {
			c.Add("Rows", "duplicate", "相邻名称重复")
			return
		}
	}
}

func BenchmarkBatchValidation(b *testing.B) {
	plan, err := tags.Prepare(reflect.TypeFor[batchRequest]())
	require.NoError(b, err)
	for _, tc := range []struct {
		name   string
		reject bool
	}{{"Pass", false}, {"Reject", true}} {
		b.Run(tc.name, func(b *testing.B) {
			q := batchRequest{Rows: make([]validationItem, 32)}
			for i := range q.Rows {
				q.Rows[i].Name = "item" + strconv.Itoa(i)
			}
			if tc.reject {
				q.Rows[len(q.Rows)-1].Name = ""
			}
			if tc.reject {
				require.ErrorIs(b, plan.Validate(&q, nil), validation.ErrInvalid)
			} else {
				require.NoError(b, plan.Validate(&q, nil))
			}
			b.ReportAllocs()
			for b.Loop() {
				if err := plan.Validate(&q, nil); (err != nil) != tc.reject {
					b.Fatalf("unexpected validation result: %v", err)
				}
			}
		})
	}
}
