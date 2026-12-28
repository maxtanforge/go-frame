package endpoint_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"regexp"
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

type validationItem struct {
	Name string              `json:"name" v:"required,max=80"`
	Rank optional.Field[int] `json:"rank" v:"gte=0" msg:"invalid rank"`
}

func BenchmarkDTOValidation(b *testing.B) {
	rules, err := tags.Prepare(reflect.TypeFor[validationItem]())
	require.NoError(b, err)
	for _, tc := range []struct {
		name string
		rank int
	}{{"Pass", 1}, {"Reject", -1}} {
		b.Run(tc.name, func(b *testing.B) {
			in := validationItem{Name: "test", Rank: optional.Field[int]{Present: true, Value: tc.rank}}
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

func TestEmptyInputContractAndHTTP(t *testing.T) {
	type draft struct {
		router.Meta `method:"POST" path:"/draft" operationId:"draft.save"`
		Count       int    `json:"count" input:"empty=omit" d:"5"`
		Title       string `json:"title" input:"trim,empty=reject"`
		Format      string `json:"format" input:"empty=omit" d:"csv" v:"oneof=csv pdf"`
	}
	api := buildAPI(t, endpoint.NewGroup("/api"), func(_ context.Context, in *draft) (string, error) {
		return strconv.Itoa(in.Count) + "/" + in.Format, nil
	}, nil)
	raw, err := openapi.Generate(api, openapi.Options{Title: "draft", Version: "1", OperationIDs: []string{"draft.save"}, IncludeEnums: true})
	require.NoError(t, err)
	raw = requestProperties(t, raw, "/api/v1/draft")
	var props map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw, &props))
	for _, tc := range []struct {
		field, value, schema string
		status               int
	}{
		{"count", `""`, `{"anyOf":[{"type":"integer"},{"type":"string","maxLength":0}]}`, 200},
		{"title", `"  "`, "", 400},
		{"title", `"\u0085\u3000"`, "", 400},
		{"title", `"\ufeff"`, "", 200},
		{"format", `""`, `{"anyOf":[{"type":"string","enum":["csv","pdf"]},{"type":"string","maxLength":0}]}`, 200},
	} {
		t.Run(tc.field, func(t *testing.T) {
			if tc.field == "title" {
				var schema map[string]string
				require.NoError(t, json.Unmarshal(props[tc.field], &schema))
				require.Len(t, schema, 2)
				require.Equal(t, "string", schema["type"])
				require.NotEmpty(t, schema["pattern"])
				var value string
				require.NoError(t, json.Unmarshal([]byte(tc.value), &value))
				matched, err := regexp.MatchString(schema["pattern"], value)
				require.NoError(t, err)
				require.Equal(t, tc.status == 200, matched)
			} else {
				require.JSONEq(t, tc.schema, string(props[tc.field]))
			}
			r := httptest.NewRequest("POST", "/api/v1/draft", strings.NewReader(`{"`+tc.field+`":`+tc.value+`}`))
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			api.ServeHTTP(w, r)
			require.Equal(t, tc.status, w.Code)
			if w.Code == 200 {
				require.Contains(t, w.Body.String(), `"data":"5/csv"`)
			}
		})
	}
}

func TestTrimmedLengthContractMatchesHTTP(t *testing.T) {
	type input struct {
		router.Meta `method:"POST" path:"/name" operationId:"name.check"`
		Name        string `json:"name" input:"trim" v:"len=3"`
	}
	api := buildAPI(t, endpoint.NewGroup("/api"), func(_ context.Context, in *input) (string, error) { return in.Name, nil }, nil)
	raw, err := openapi.Generate(api, openapi.Options{Title: "name", Version: "1", OperationIDs: []string{"name.check"}})
	require.NoError(t, err)
	var props map[string]map[string]any
	require.NoError(t, json.Unmarshal(requestProperties(t, raw, "/api/v1/name"), &props))
	name := props["name"]
	require.NotContains(t, name, "maxLength")
	require.NotContains(t, name, "minLength")
	require.NotEmpty(t, name["pattern"])
	pattern := regexp.MustCompile(name["pattern"].(string))
	for _, tc := range []struct {
		value  string
		status int
	}{
		{" abc ", 200}, {" a ", 400}, {"abc", 200}, {"abcd", 400}, {"   ", 400},
		{"\u3000中\n文\u00a0", 200}, {"\u3000文\u3000", 400},
	} {
		body, err := json.Marshal(map[string]string{"name": tc.value})
		require.NoError(t, err)
		r := httptest.NewRequest("POST", "/api/v1/name", strings.NewReader(string(body)))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		require.Equal(t, tc.status, w.Code, tc.value)
		require.Equal(t, tc.status == 200, pattern.MatchString(tc.value), tc.value)
	}
}

func TestTrimmedEnumContractMatchesHTTP(t *testing.T) {
	type filter struct {
		router.Meta `method:"POST" path:"/filter" operationId:"filter.run"`
		Kind        string `json:"kind" input:"trim,empty=omit" d:"x" v:"oneof=x y a.b c+"`
	}
	api := buildAPI(t, endpoint.NewGroup("/api"), func(_ context.Context, in *filter) (string, error) { return in.Kind, nil }, nil)
	opts := openapi.Options{Title: "filter", Version: "1", OperationIDs: []string{"filter.run"}, IncludeEnums: true}
	raw, err := openapi.Generate(api, opts)
	require.NoError(t, err)
	var props map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(requestProperties(t, raw, "/api/v1/filter"), &props))
	raw = props["kind"]
	var prop struct {
		AnyOf []struct {
			Pattern string   `json:"pattern"`
			Enum    []string `json:"enum"`
		} `json:"anyOf"`
	}
	require.NoError(t, json.Unmarshal(raw, &prop))
	require.Len(t, prop.AnyOf, 3)
	require.Equal(t, []string{"x", "y", "a.b", "c+"}, prop.AnyOf[0].Enum)
	for _, tc := range []struct {
		value string
		ok    bool
	}{
		{" y ", true}, {"x", true}, {"\ta.b\n", true}, {"aXb", false}, {"c+", true}, {"ccc", false}, {" ", true}, {"oops", false},
	} {
		body, err := json.Marshal(map[string]string{"kind": tc.value})
		require.NoError(t, err)
		r := httptest.NewRequest("POST", "/api/v1/filter", strings.NewReader(string(body)))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		allowed := false
		for _, branch := range prop.AnyOf[1:] {
			require.NotEmpty(t, branch.Pattern)
			allowed = allowed || regexp.MustCompile(branch.Pattern).MatchString(tc.value)
		}
		require.Equal(t, tc.ok, allowed, tc.value)
		require.Equal(t, tc.ok, w.Code == 200, tc.value)
	}
	opts.IncludeEnums = false
	hidden, err := openapi.Generate(api, opts)
	require.NoError(t, err)
	require.NotContains(t, string(hidden), "a.b")
	require.NotContains(t, string(hidden), `a\\.b`)
}

func requestProperties(t *testing.T, raw []byte, path string) json.RawMessage {
	t.Helper()
	for _, key := range []string{"paths", path, "post", "requestBody", "content", "application/json", "schema", "properties"} {
		var obj map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(raw, &obj))
		require.Contains(t, obj, key)
		raw = obj[key]
	}
	return raw
}
