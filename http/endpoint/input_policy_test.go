package endpoint_test

import (
	"context"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/maxtanforge/go-frame/http/binding"
	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/openapi"
	"github.com/maxtanforge/go-frame/http/request"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/optional"
	"github.com/maxtanforge/go-frame/validation/tags"
	"github.com/stretchr/testify/require"
)

func TestMessageSelectionAndGroupDateDefault(t *testing.T) {
	type entry struct {
		Date time.Time           `json:"date" d:"2024-02-29"`
		Rank optional.Field[int] `json:"rank" input:"accept=string" v:"gte=0" msg:"invalid rank"`
	}
	type change struct {
		router.Meta `method:"PATCH" path:"/{id}"`
		ID          int `path:"id"`
		Body        struct {
			Rows []entry `json:"rows" v:"min=1"`
		}
	}
	var dates int
	opts := binding.Options{Limits: request.Options{}.WithInput(func(_ request.Source, f reflect.StructField) request.InputRule {
		if f.Type == reflect.TypeFor[time.Time]() {
			dates++
			return request.InputRule{Input: "time=date"}
		}
		return request.InputRule{}
	}), Validation: tags.Options{Messages: map[string]string{
		"Body.Rows[].Rank.nullable": "no null",
		"Body.Rows[].Rank.type":     "bad number",
		"Body.Rows[1].Rank.type":    "second number",
		"Body.Rows[].Rank.gte":      "nonnegative",
	}}}
	api := buildAPI(t, endpoint.NewGroup("/api").Binding(opts), func(_ context.Context, in *change) (string, error) {
		return in.Body.Rows[0].Date.Format(time.DateOnly), nil
	}, nil)
	require.Equal(t, 1, dates)
	for _, tc := range []struct {
		rows, want string
		status     int
	}{
		{`[{}]`, "2024-02-29", 200},
		{`[{"rank":null}]`, "no null", 400},
		{`[{"rank":"bad"}]`, "bad number", 400},
		{`[{},{"rank":"bad"}]`, "second number", 400},
		{`[{},{"rank":-1}]`, "nonnegative", 400},
	} {
		r := httptest.NewRequest("PATCH", "/api/v1/1", strings.NewReader(`{"rows":`+tc.rows+"}"))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		require.Equal(t, tc.status, w.Code, w.Body.String())
		require.Contains(t, w.Body.String(), tc.want)
	}
	require.Equal(t, 1, dates)
	_, err := binding.JSON(func(context.Context, *entry) (*string, error) { return nil, nil }, opts)
	require.NoError(t, err)
	require.Equal(t, 2, dates)
}

func TestJSONDefaultChecks(t *testing.T) {
	for _, raw := range []string{"not-json", "null", "{} []", `{"key":1,"key":2}`, `[[]]`} {
		typ := reflect.StructOf([]reflect.StructField{{Name: "Config", Type: reflect.TypeFor[string](), Tag: reflect.StructTag(`json:"config" input:"accept=json" d:` + strconv.Quote(raw))}})
		_, err := request.PrepareType(typ, request.Options{Source: request.JSON, MaxDepth: 2}, false)
		require.ErrorIs(t, err, request.ErrSchema, raw)
	}
	type settings struct {
		Config string `json:"config" input:"accept=json" d:"[9007199254740993, 1.20]"`
	}
	s, err := request.Prepare[settings](request.Options{Source: request.JSON})
	require.NoError(t, err)
	require.Equal(t, "[9007199254740993, 1.20]", s.Fields()[0].Default)
	type invalid struct {
		router.Meta `method:"POST" path:"/create"`
		Config      string `json:"config" input:"accept=json" d:"notJSON"`
	}
	require.ErrorIs(t, endpoint.NewGroup("/api").Bind(func(context.Context, *invalid) error { return nil }), request.ErrSchema)
}

func BenchmarkDTOValidation(b *testing.B) {
	type item struct {
		Name string              `json:"name" v:"required,max=80"`
		Rank optional.Field[int] `json:"rank" v:"gte=0" msg:"invalid rank"`
	}
	rules, err := tags.Prepare(reflect.TypeFor[item]())
	require.NoError(b, err)
	for _, tc := range []struct {
		name string
		rank int
	}{{"Pass", 1}, {"Reject", -1}} {
		b.Run(tc.name, func(b *testing.B) {
			in := item{Name: "test", Rank: optional.Field[int]{Present: true, Value: tc.rank}}
			b.ReportAllocs()
			for b.Loop() {
				if err := rules.Validate(&in, nil); (err != nil) != (tc.rank < 0) {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestEmbeddedPresenceWithRequiredItems(t *testing.T) {
	type Fields struct {
		IDs optional.Field[[]*int] `json:"ids" v:"dive,present"`
	}
	type create struct {
		router.Meta `method:"POST" path:"/save"`
		Fields      `present:"IDs"`
	}
	api := buildAPI(t, endpoint.NewGroup("/api"), func(context.Context, *create) (string, error) { return "ok", nil }, nil)
	for _, tc := range []struct {
		body   string
		status int
	}{
		{`{"ids":[0]}`, 200}, {`{"ids":[null]}`, 400}, {`{}`, 400},
	} {
		r := httptest.NewRequest("POST", "/api/v1/save", strings.NewReader(tc.body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		require.Equal(t, tc.status, w.Code, w.Body.String())
	}
}

func TestStringEncodedNumericConstraint(t *testing.T) {
	type create struct {
		router.Meta `method:"POST" path:"/save" operationId:"save"`
		Count       int `json:"count,string" v:"gte=10"`
	}
	api := buildAPI(t, endpoint.NewGroup("/api"), func(context.Context, *create) (string, error) { return "ok", nil }, nil)
	r := httptest.NewRequest("POST", "/api/v1/save", strings.NewReader(`{"count":"12"}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	api.ServeHTTP(w, r)
	require.Equal(t, 200, w.Code, w.Body.String())
	doc, err := openapi.Generate(api, openapi.Options{Title: "test", Version: "v1", OperationIDs: []string{"save"}})
	require.NoError(t, err)
	require.Contains(t, string(doc), `"count":{"type":"string"}`)
	require.NotContains(t, string(doc), "minLength")
}
