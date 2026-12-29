package document

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/id"
	"github.com/maxtanforge/go-frame/internal/dtofields"
	"github.com/stretchr/testify/require"
)

func TestInputWireSchemas(t *testing.T) {
	for _, tc := range []struct {
		name               string
		wire               any
		input, rules, want string
	}{
		{"empty omitted", 0, "empty=omit", "", `{"anyOf":[{"type":"integer"},{"type":"string","maxLength":0}]}`},
		{"empty rejected", "", "empty=reject", "", `{"type":"string","minLength":1}`},
		{"empty required", "", "empty=omit", "present", `{"type":"string","minLength":1}`},
		{"empty numeric required", 0, "empty=omit", "present", `{"type":"integer"}`},
		{"empty enum", "", "empty=omit", "oneof=csv pdf", `{"anyOf":[{"type":"string","enum":["csv","pdf"]},{"type":"string","maxLength":0}]}`},
		{"min preserved", "", "empty=reject", "min=3", `{"type":"string","minLength":3}`},
		{"date or millis", time.Time{}, "time=date,accept=millis", "", `{"anyOf":[{"type":"string","format":"date"},{"type":"integer"}]}`},
		{"timestamp", time.Time{}, "time=rfc3339", "", `{"type":"string","format":"date-time"}`},
		{"local datetime", time.Time{}, "time=datetime", "", `{"type":"string"}`},
		{"default millis", time.Time{}, "", "", `{"type":"integer"}`},
		{"identifier", id.ID(42), "", "", `{"type":"string"}`},
		{"json value", "", "accept=json", "", `{"not":{"type":"null"}}`},
		{"json with null", "", "accept=json,null=omit", "", `{}`},
		{"numeric list", []int{}, "accept=string", "", `{"type":"array","items":{"anyOf":[{"type":"integer"},{"type":"string","pattern":"^-?[0-9]+$"}]}}`},
		{"unsigned text", uint(0), "accept=string", "", `{"anyOf":[{"type":"integer","minimum":0},{"type":"string","pattern":"^[0-9]+$"}]}`},
		{"optional unique array", []string{}, "", "omitempty,unique,dive,min=1", `{"type":"array","uniqueItems":true,"items":{"type":"string","minLength":1}}`},
		{"array enum", []string{}, "", "min=1,max=3,dive,oneof=csv pdf", `{"type":"array","minItems":1,"maxItems":3,"items":{"type":"string","enum":["csv","pdf"]}}`},
		{"string bounds", "", "", "min=2,max=9", `{"type":"string","minLength":2,"maxLength":9}`},
		{"small enum", 0, "", "oneof=0 1", `{"type":"integer","enum":[0,1]}`},
		{"numeric text", "", "accept=number", "", `{"anyOf":[{"type":"string"},{"type":"number"}]}`},
		{"omit null", false, "null=omit", "", `{"anyOf":[{"type":"boolean"},{"type":"null"}]}`},
		{"required", false, "null=omit", "required", `{"type":"boolean"}`},
		{"required elements", []*int{}, "", "dive,present", `{"type":"array","items":{"type":"integer"}}`},
		{"nullable elements", []*uint{}, "", "", `{"type":"array","items":{"anyOf":[{"type":"integer","minimum":0},{"type":"null"}]}}`},
		{"exclusive range", 0.0, "", "gt=-1,lt=10", `{"type":"number","exclusiveMinimum":-1,"exclusiveMaximum":10}`},
		{"inclusive range", 0, "", "gte=0,lte=3", `{"type":"integer","minimum":0,"maximum":3}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in, valid := dtofields.ParseInput(tc.input)
			require.True(t, valid)
			s, _ := inputSchema(Parameter{Source: "json", WireType: reflect.TypeOf(tc.wire), Rules: tc.rules, Required: dtofields.Required(tc.rules, false, false)}, in, true)
			raw, err := json.Marshal(s)
			require.NoError(t, err)
			require.JSONEq(t, tc.want, string(raw))
		})
	}
}

func TestTrimmedWireWhitespace(t *testing.T) {
	blank := "\u0085\u00a0\u3000"
	omit, _ := inputSchema(Parameter{WireType: reflect.TypeFor[bool]()}, dtofields.Input{Trim: true, Empty: "omit"}, false)
	reject, _ := inputSchema(Parameter{WireType: reflect.TypeFor[string]()}, dtofields.Input{Trim: true, Empty: "reject", Accept: "integer"}, false)
	number, _ := inputSchema(Parameter{WireType: reflect.TypeFor[int]()}, dtofields.Input{Trim: true, Accept: "string"}, false)
	omitted := omit["anyOf"].([]object)
	required := reject["anyOf"].([]object)
	require.Len(t, omitted, 2)
	require.Len(t, required, 2)
	require.Equal(t, "string", omitted[1]["type"])
	require.Equal(t, "string", required[0]["type"])
	require.Equal(t, scalar("boolean"), omitted[0])
	require.Equal(t, scalar("integer"), required[1])
	require.Regexp(t, omitted[1]["pattern"].(string), blank)
	require.NotRegexp(t, omitted[1]["pattern"].(string), "\ufeff")
	require.NotRegexp(t, required[0]["pattern"].(string), blank)
	require.Regexp(t, required[0]["pattern"].(string), "\ufeff")
	require.Regexp(t, number["anyOf"].([]object)[1]["pattern"].(string), blank+"42"+blank)
}

func TestTrimmedStringBounds(t *testing.T) {
	for _, tc := range []struct {
		rules, empty string
		yes, no      []string
	}{
		{"len=0", "", []string{"", "  "}, []string{"a"}},
		{"len=1", "", []string{" a "}, []string{" ", "ab"}},
		{"min=2", "", []string{" ab ", "a b"}, []string{" a ", ""}},
		{"max=2", "", []string{"", " ", " a ", " ab "}, []string{"a b"}},
		{"gte=1,lte=3", "", []string{" a ", "a b"}, []string{"  ", "abcd"}},
		{"max=2", "reject", []string{"ab"}, []string{"", " ", "abc"}},
		{"len=0", "reject", nil, []string{"", " ", "x"}},
	} {
		t.Run(tc.rules+tc.empty, func(t *testing.T) {
			s, _ := inputSchema(Parameter{WireType: reflect.TypeFor[string](), Rules: tc.rules}, dtofields.Input{Trim: true, Empty: tc.empty}, false)
			require.NotEmpty(t, s["pattern"])
			for _, str := range tc.yes {
				require.Regexp(t, s["pattern"].(string), str)
			}
			for _, str := range tc.no {
				require.NotRegexp(t, s["pattern"].(string), str)
			}
		})
	}
}

func TestTrimmedEnumLengthAndOmission(t *testing.T) {
	p := Parameter{WireType: reflect.TypeFor[string](), Rules: "len=3,oneof=csv pdf x"}
	s, _ := inputSchema(p, dtofields.Input{Trim: true, Empty: "omit"}, true)
	branches := s["anyOf"].([]object)
	require.Len(t, branches, 2)
	require.Regexp(t, branches[0]["pattern"].(string), " csv ")
	require.NotRegexp(t, branches[0]["pattern"].(string), " x ")
	require.Equal(t, []any{"csv", "pdf", "x"}, branches[0]["anyOf"].([]object)[0]["enum"])
	require.Regexp(t, branches[1]["pattern"].(string), "  ")
}

func TestResponseWireSchema(t *testing.T) {
	type Meta struct {
		ID      id.ID  `json:"id"`
		Ignored string `json:"-"`
	}
	type response struct {
		*Meta
		At      time.Time          `json:"at"`
		Updated respond.MillisTime `json:"updated"`
		Amount  json.Number        `json:"amount"`
		Raw     json.RawMessage    `json:"raw"`
		Payload []byte             `json:"payload"`
		Flags   map[string]bool    `json:"flags"`
		Counter *int64             `json:"counter,string"`
		Points  [2]float64         `json:"points"`
	}
	builder := responseBuilder{remaining: 1024, millisTime: reflect.TypeFor[respond.MillisTime]()}
	raw, err := json.Marshal(builder.schema(reflect.TypeFor[response](), 0))
	require.NoError(t, err)
	require.Equal(t, "custom JSON or text encoder", builder.reason)
	require.JSONEq(t, `{"type":"object","properties":{
		"id":{"type":"string"},
		"at":{"type":"string","format":"date-time"},
		"updated":{"type":"integer"},
		"amount":{"type":"number"},
		"raw":{},
		"payload":{"anyOf":[{"type":"string","contentEncoding":"base64"},{"type":"null"}]},
		"flags":{"anyOf":[{"type":"object","additionalProperties":{"type":"boolean"}},{"type":"null"}]},
		"counter":{"anyOf":[{"type":"string"},{"type":"null"}]},
		"points":{"type":"array","items":{"type":"number"}}
	}}`, string(raw))
}

func TestRecursiveResponseStopsAtBudget(t *testing.T) {
	type node struct {
		Child *node `json:"child"`
	}
	builder := responseBuilder{remaining: 2}
	s := builder.schema(reflect.TypeFor[node](), 0)
	require.Zero(t, builder.remaining)
	require.Equal(t, "schema limit exceeded", builder.reason)
	raw, err := json.Marshal(s)
	require.NoError(t, err)
	require.JSONEq(t, `{"type":"object","properties":{"child":{"anyOf":[{},{"type":"null"}]}}}`, string(raw))
}

func TestUnsupportedMapKey(t *testing.T) {
	builder := responseBuilder{remaining: 10}
	builder.schema(reflect.TypeFor[map[int]string](), 0)
	require.Empty(t, builder.reason)
	builder.schema(reflect.TypeFor[map[bool]string](), 0)
	require.Equal(t, "unsupported map key", builder.reason)
}
