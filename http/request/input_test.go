package request_test

import (
	"errors"
	"io"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/maxtanforge/go-frame/http/request"
	"github.com/maxtanforge/go-frame/optional"
	"github.com/maxtanforge/go-frame/pagination"
	"github.com/maxtanforge/go-frame/validation"
	"github.com/stretchr/testify/require"
)

type compatInput struct {
	Code  string              `json:"code" input:"trim,accept=integer"`
	Price string              `json:"price" input:"accept=number"`
	Size  int8                `json:"size" d:"5" input:"trim,empty=omit,accept=string"`
	Sort  optional.Field[int] `json:"sort" input:"accept=string,null=omit"`
	Flag  *int                `json:"flag" input:"null=reject"`
	When  time.Time           `json:"when" input:"time=date"`
}

func TestInputCompatibility(t *testing.T) {
	p, e := request.Prepare[compatInput](request.Options{Source: request.JSON})
	require.NoError(t, e)

	body := `{"code":9007199254740993,"price":1.20,"size":"  ","sort":null,"when":"2024-02-29","extra":1}`
	r := httptest.NewRequest("POST", "/", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	v, st, e := p.Decode(httptest.NewRecorder(), r, nil)
	require.NoError(t, e)
	require.Equal(t, "9007199254740993", v.Code)
	require.Equal(t, "1.20", v.Price)
	require.EqualValues(t, 5, v.Size)
	require.False(t, v.Sort.Present)
	require.True(t, st["Sort"].RawNull)
	require.True(t, st["Size"].Omitted)
	require.False(t, st["Sort"].Present)
	require.Equal(t, 29, v.When.Day())
	for _, raw := range []string{`{"code":1.2}`, `{"size":"1e1"}`, `{"size":"128"}`, `{"size":"12xyz"}`, `{"flag":null}`, `{"size":1,"size":2}`, `{"when":"2023-02-29"}`, `{"price":true}`} {
		r := httptest.NewRequest("POST", "/", strings.NewReader(raw))
		r.Header.Set("Content-Type", "application/json")
		_, _, err := p.Decode(httptest.NewRecorder(), r, nil)
		require.Error(t, err, raw)
	}
}
func TestInputPolicySources(t *testing.T) {
	type search struct {
		Page int `query:"page" d:"1" input:"trim,empty=omit"`
	}
	p, err := request.Prepare[search](request.Options{Source: request.Query})
	require.NoError(t, err)
	for query, want := range map[string]int{"": 1, "?page=+": 1, "?page=0": 0, "?page=+2+": 2, "?page=3&extra=4": 3} {
		v, _, err := p.Decode(httptest.NewRecorder(), httptest.NewRequest("GET", "/"+query, nil), nil)
		require.NoError(t, err)
		require.Equal(t, want, v.Page)
	}
	_, _, err = p.Decode(httptest.NewRecorder(), httptest.NewRequest("GET", "/?page=&page=1", nil), nil)
	require.Error(t, err)
	_, err = request.Prepare[struct {
		N int `input:"accept=integer"`
	}](request.Options{Source: request.JSON})
	require.ErrorIs(t, err, request.ErrSchema)
	_, err = request.Prepare[struct {
		N int `input:"empty=omit"`
	}](request.Options{Source: request.Path})
	require.ErrorIs(t, err, request.ErrSchema)
}

func TestPatchCompatibility(t *testing.T) {
	type patch struct {
		Note optional.Field[string] `json:"note" nullable:"true"`
		Sort *int                   `json:"sort" input:"trim,empty=omit,accept=string"`
		Code string                 `json:"code" input:"accept=integer"`
		Time time.Time              `json:"time" input:"time=datetime"`
	}
	p, err := request.Prepare[patch](request.Options{Source: request.JSON, IgnoreUnknown: true, Location: time.FixedZone("local", 8*3600)})
	require.NoError(t, err)
	for _, tc := range []struct {
		body                string
		present, null, omit bool
	}{
		{`{"unexpected":true}`, false, false, false},
		{`{"note":null,"sort":" "}`, true, true, true},
		{`{"note":"","sort":"0","time":"2026-04-01 12:00:00","code":"00123"}`, true, false, false},
	} {
		r := httptest.NewRequest("POST", "/", strings.NewReader(tc.body))
		r.Header.Set("Content-Type", "application/json")
		v, states, e := p.Decode(httptest.NewRecorder(), r, nil)
		require.NoError(t, e)
		require.Equal(t, tc.present, v.Note.Present)
		require.Equal(t, tc.null, v.Note.Null)
		require.Equal(t, tc.omit, states["Sort"].Omitted)
		if tc.present && !tc.null {
			require.NotNil(t, v.Sort)
			require.Zero(t, *v.Sort)
			require.Equal(t, 4, v.Time.UTC().Hour())
			require.Equal(t, "00123", v.Code)
		} else {
			require.Nil(t, v.Sort)
		}
	}
}

func TestDateOrMilliseconds(t *testing.T) {
	type leave struct {
		Day *time.Time `json:"day" input:"time=date,accept=millis"`
	}
	zone := time.FixedZone("local", 8*3600)
	p, err := request.Prepare[leave](request.Options{Source: request.JSON, Location: zone})
	require.NoError(t, err)
	for _, tc := range []struct {
		input string
		valid bool
	}{{`"2024-01-01"`, true}, {"1704038400000", true}, {"1704042000000", true}, {"1704038400000.5", false}, {"1e3", false}, {`"1704038400000"`, false}, {"9223372036854775807", false}} {
		r := httptest.NewRequest("POST", "/", strings.NewReader(`{"day":`+tc.input+"}"))
		r.Header.Set("Content-Type", "application/json")
		v, _, e := p.Decode(httptest.NewRecorder(), r, nil)
		if tc.valid {
			require.NoError(t, e)
			require.Equal(t, time.Date(2024, 1, 1, 0, 0, 0, 0, zone), *v.Day)
		} else {
			require.Error(t, e)
		}
	}
}

func TestPreparedGroupInput(t *testing.T) {
	type query struct {
		pagination.Input
		Sort string `query:"sort" input:"trim"`
	}
	calls := 0
	rule := func(src request.Source, _ reflect.StructField) request.InputRule {
		calls++
		require.Equal(t, request.Query, src)
		return request.InputRule{Input: "trim,empty=omit", First: true, Text: func(s string) (string, bool, error) {
			return strings.TrimSuffix(s, "px"), s == "auto", nil
		}}
	}
	p, err := request.Prepare[query](request.Options{Source: request.Query}.WithInput(rule))
	require.NoError(t, err)
	require.Equal(t, 2, calls)
	v, states, err := p.Decode(httptest.NewRecorder(), httptest.NewRequest("GET", "/?current=3&current=8&size=+80px+&sort=+abcpx+", nil), nil)
	require.NoError(t, err)
	w, err := v.Window()
	require.NoError(t, err)
	require.EqualValues(t, 160, w.Offset())
	require.Equal(t, "abcpx", v.Sort)
	require.True(t, states["Input.Size"].Present)
	v, states, err = p.Decode(httptest.NewRecorder(), httptest.NewRequest("GET", "/?current=auto&size=+", nil), nil)
	require.NoError(t, err)
	require.EqualValues(t, 1, v.Current)
	require.EqualValues(t, 20, v.Size)
	require.True(t, states["Input.Current"].Omitted)
	require.True(t, states["Input.Size"].Omitted)
	require.Equal(t, 2, calls)
	_, _, err = p.Decode(httptest.NewRecorder(), httptest.NewRequest("GET", "/?sort=x&sort=y", nil), nil)
	require.Error(t, err)
}

func TestInputRulePreservesSourceChecks(t *testing.T) {
	type payload struct {
		Code string `json:"code"`
	}
	calls := 0
	rule := func(_ request.Source, _ reflect.StructField) request.InputRule {
		return request.InputRule{Input: "accept=number,null=omit", Text: func(s string) (string, bool, error) {
			calls++
			if s == "bad" {
				return "", false, errors.New("private")
			}
			return s, false, nil
		}}
	}
	p, err := request.Prepare[payload](request.Options{Source: request.JSON, MaxBytes: 40}.WithInput(rule))
	require.NoError(t, err)
	decode := func(body string) (payload, error) {
		r := httptest.NewRequest("POST", "/", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		v, _, err := p.Decode(httptest.NewRecorder(), r, nil)
		return v, err
	}
	for _, body := range []string{`{"code":"a","code":"b"}`, `{"code":"` + strings.Repeat("a", 45) + `"}`} {
		_, err := decode(body)
		require.Error(t, err)
	}
	require.Zero(t, calls)
	v, err := decode(`{"code":9007199254740993}`)
	require.NoError(t, err)
	require.Equal(t, "9007199254740993", v.Code)
	_, err = decode(`{"code":"bad"}`)
	require.Error(t, err)
	require.NotContains(t, err.Error(), "private")
	path, err := request.Prepare[payload](request.Options{Source: request.Path}.WithInput(rule))
	require.NoError(t, err)
	v, _, err = path.Decode(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil), map[string]string{"code": "bad"})
	require.NoError(t, err)
	require.Equal(t, "bad", v.Code)
}

func TestPaginationIssueOrderAndCodes(t *testing.T) {
	type query struct{ pagination.Input }
	p, err := request.Prepare[query](request.Options{Source: request.Query})
	require.NoError(t, err)
	for _, tc := range []struct {
		query string
		codes []string
	}{
		{"current=0&size=3000", []string{"min", "max"}},
		{"current=0&size=bad", []string{"min", "type"}},
		{"current=bad&size=0", []string{"type", "min"}},
		{"current=9223372036854775807", []string{"offset"}},
	} {
		_, states, err := p.Decode(httptest.NewRecorder(), httptest.NewRequest("GET", "/?"+tc.query, nil), nil)
		var es *validation.Errors
		require.ErrorAs(t, err, &es)
		issues := es.Issues()
		require.Len(t, issues, len(tc.codes))
		for i, code := range tc.codes {
			require.Equal(t, code, issues[i].Code)
		}
		require.Equal(t, validation.Path{"current"}, issues[0].Path)
		require.True(t, states["Input.Current"].Invalid)
	}
}

func TestInputRuleInvalidDefaultsFailBeforeServing(t *testing.T) {
	type dto struct{ Name string }
	for _, rule := range []request.InputRule{{First: true}, {Input: "accept=string"}, {Input: "typo"}} {
		opts := request.Options{Source: request.JSON}.WithInput(func(request.Source, reflect.StructField) request.InputRule { return rule })
		_, err := request.Prepare[dto](opts)
		require.ErrorIs(t, err, request.ErrSchema)
		_, err = request.Prepare[dto](opts.WithInput(nil))
		require.NoError(t, err)
	}
}

func TestJSONSubtree(t *testing.T) {
	type row struct {
		Value string `json:"value" input:"accept=json,null=omit"`
	}
	type payload struct {
		Rows []row `json:"rows"`
	}
	s, err := request.Prepare[payload](request.Options{Source: request.JSON})
	require.NoError(t, err)
	decode := func(raw string) (payload, error) {
		r := httptest.NewRequest("POST", "/", strings.NewReader(raw))
		r.Header.Set("Content-Type", "application/json")
		out, _, err := s.Decode(httptest.NewRecorder(), r, nil)
		return out, err
	}
	for _, raw := range []string{`{"list":[9007199254740993,1.20,null,true]}`, `[1,2]`, `"hello"`, `false`, `3.001e5`} {
		v, err := decode(`{"rows":[{"value":` + raw + `},{"value":null}]}`)
		require.NoError(t, err)
		require.Equal(t, []row{{Value: raw}, {}}, v.Rows)
	}
	got, err := decode(`{"rows":[{"value":1,"extra":2}]}`)
	require.NoError(t, err)
	require.Equal(t, []row{{Value: "1"}}, got.Rows)
	for _, raw := range []string{`{"rows":[{"value":{"x":1,"x":2}}]}`, `{"rows":[{"value":` + strings.Repeat("[", 100) + strings.Repeat("]", 100) + `}]}`} {
		_, err = decode(raw)
		require.Error(t, err)
	}
	_, err = request.Prepare[struct {
		V string `json:"v" input:"accept=json,trim"`
	}](request.Options{Source: request.JSON})
	require.ErrorIs(t, err, request.ErrSchema)
}

func BenchmarkPreparedJSON(b *testing.B) {
	type doc struct {
		Ref   string `json:"ref"`
		Extra string `json:"extra" input:"accept=json"`
	}
	compat := request.Options{Source: request.JSON}.WithInput(func(_ request.Source, _ reflect.StructField) request.InputRule {
		return request.InputRule{Input: "accept=integer"}
	})
	for _, tc := range []struct {
		name, body string
		opts       request.Options
	}{
		{"Strict", `{"ref":"9007199254740993"}`, request.Options{Source: request.JSON}},
		{"Numeric", `{"ref":9007199254740993}`, compat},
		{"Subtree", `{"ref":9007199254740993,"extra":{"filters":[1,2,3]}}`, compat},
	} {
		b.Run(tc.name, func(b *testing.B) {
			plan, err := request.Prepare[doc](tc.opts)
			require.NoError(b, err)
			r := httptest.NewRequest("POST", "/", nil)
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			b.ReportAllocs()
			for b.Loop() {
				r.Body = io.NopCloser(strings.NewReader(tc.body))
				v, _, err := plan.Decode(w, r, nil)
				if err != nil || v.Ref != "9007199254740993" {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestExplicitSliceConversions(t *testing.T) {
	type batch struct {
		Ranks   optional.Field[[]int8] `json:"ranks" input:"trim,accept=string"`
		Codes   []string               `json:"codes" input:"accept=integer"`
		Amounts []*string              `json:"amounts" input:"accept=number"`
	}
	s, err := request.Prepare[batch](request.Options{Source: request.JSON})
	require.NoError(t, err)
	decode := func(body string) (batch, error) {
		r := httptest.NewRequest("POST", "/", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		v, _, err := s.Decode(httptest.NewRecorder(), r, nil)
		return v, err
	}
	v, err := decode(`{"ranks":[" 0 ",1,"-128"],"codes":["001",9007199254740993],"amounts":[null,1.20,3e5]}`)
	require.NoError(t, err)
	require.Equal(t, []int8{0, 1, -128}, v.Ranks.Value)
	require.Equal(t, []string{"001", "9007199254740993"}, v.Codes)
	require.Nil(t, v.Amounts[0])
	require.Equal(t, "1.20", *v.Amounts[1])
	require.Equal(t, "3e5", *v.Amounts[2])
	for _, item := range []string{`"128"`, `"12abc"`, `"1.0"`, `""`, `null`, `true`} {
		_, err = decode(`{"ranks":[1,` + item + `]}`)
		var issues *validation.Errors
		require.ErrorAs(t, err, &issues)
		require.Equal(t, validation.Path{"ranks", 1}, issues.Issues()[0].Path)
	}
	_, err = decode(`{"codes":[1.20]}`)
	require.Error(t, err)
	_, err = request.Prepare[struct {
		Ranks []int `json:"ranks" input:"accept=string,empty=omit"`
	}](request.Options{Source: request.JSON})
	require.ErrorIs(t, err, request.ErrSchema)
}

func TestStrictNestedUnknownIssuesFollowFieldErrors(t *testing.T) {
	type item struct {
		ID int `json:"id"`
	}
	type input struct {
		Child item   `json:"child"`
		Rows  []item `json:"rows"`
		Count int    `json:"count"`
	}
	p, err := request.Prepare[input](request.Options{Source: request.JSON, RejectUnknown: true})
	require.NoError(t, err)
	r := httptest.NewRequest("POST", "/", strings.NewReader(`{"child":{"extra":1},"rows":[{"extra":2},{"id":"bad"}],"count":"bad"}`))
	r.Header.Set("Content-Type", "application/json")
	_, _, err = p.Decode(httptest.NewRecorder(), r, nil)
	var all *validation.Errors
	require.ErrorAs(t, err, &all)
	issues := all.Issues()
	require.Len(t, issues, 4)
	require.Equal(t, validation.Path{"rows", 1, "id"}, issues[0].Path)
	require.Equal(t, validation.Path{"count"}, issues[1].Path)
	for _, issue := range issues[2:] {
		require.Empty(t, issue.Path)
		require.Equal(t, "validation", issue.Code)
	}
}

func TestUnknownFieldOptions(t *testing.T) {
	type input struct{ ID int }
	_, err := request.Prepare[input](request.Options{Source: request.JSON, RejectUnknown: true, IgnoreUnknown: true})
	require.ErrorIs(t, err, request.ErrSchema)
	path, err := request.Prepare[input](request.Options{Source: request.Path, IgnoreUnknown: true})
	require.NoError(t, err)
	_, _, err = path.Decode(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil), map[string]string{"id": "1", "extra": "2"})
	require.Error(t, err)
	form, err := request.Prepare[input](request.Options{Source: request.Form, RejectUnknown: true})
	require.NoError(t, err)
	_, _, err = form.DecodeFormValues(map[string][]string{"id": {"1"}, "extra": {"2"}})
	require.Error(t, err)
}

func TestOptionsWithDefaults(t *testing.T) {
	base := request.Options{Source: request.Query, Location: time.UTC, MaxBytes: 100, MaxDepth: 4, MaxItems: 20, MaxFields: 6, RejectUnknown: true, Pagination: pagination.DefaultPolicy()}
	require.Equal(t, base, request.Options{}.WithDefaults(base))
	child := request.Options{Source: request.JSON, MaxItems: 3, IgnoreUnknown: true}.WithDefaults(base)
	require.Equal(t, request.JSON, child.Source)
	require.Equal(t, 3, child.MaxItems)
	require.Equal(t, base.MaxBytes, child.MaxBytes)
	require.True(t, child.IgnoreUnknown)
	require.False(t, child.RejectUnknown)
	require.True(t, base.RejectUnknown)
	_, err := request.Prepare[struct{ N int }](request.Options{MaxBytes: -1}.WithDefaults(base))
	require.ErrorIs(t, err, request.ErrSchema)
}

func TestRejectMisplacedPresenceWrapper(t *testing.T) {
	for _, typ := range []reflect.Type{
		reflect.TypeFor[optional.Field[string]](),
		reflect.TypeFor[struct{ Name *optional.Field[string] }](),
		reflect.TypeFor[struct{ Names []optional.Field[string] }](),
		reflect.TypeFor[struct{ Names []*optional.Field[string] }](),
		reflect.TypeFor[struct {
			Name optional.Field[optional.Field[string]]
		}](),
		reflect.TypeFor[struct{ optional.Field[string] }](),
	} {
		_, err := request.PrepareType(typ, request.Options{Source: request.JSON}, false)
		require.ErrorIs(t, err, request.ErrSchema, "%v", typ)
	}
	_, err := request.Prepare[struct{ Names optional.Field[[]string] }](request.Options{Source: request.JSON})
	require.NoError(t, err)
}
