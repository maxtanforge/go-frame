package openapi

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/id"
	"github.com/stretchr/testify/require"
)

func TestInputWireSchemas(t *testing.T) {
	for _, tc := range []struct {
		name               string
		wire               any
		input, rules, want string
	}{
		{"date or millis", time.Time{}, "time=date,accept=millis", "", `{"anyOf":[{"type":"string","format":"date"},{"type":"integer"}]}`},
		{"timestamp", time.Time{}, "time=rfc3339", "", `{"type":"string","format":"date-time"}`},
		{"local datetime", time.Time{}, "time=datetime", "", `{"type":"string"}`},
		{"default millis", time.Time{}, "", "", `{"type":"integer"}`},
		{"identifier", id.ID(42), "", "", `{"type":"string"}`},
		{"numeric text", "", "accept=number", "", `{"anyOf":[{"type":"string"},{"type":"number"}]}`},
		{"omit null", false, "null=omit", "", `{"anyOf":[{"type":"boolean"},{"type":"null"}]}`},
		{"required", false, "null=omit", "required", `{"type":"boolean"}`},
		{"nullable elements", []*uint{}, "", "", `{"type":"array","items":{"anyOf":[{"type":"integer","minimum":0},{"type":"null"}]}}`},
		{"exclusive range", 0.0, "", "gt=-1,lt=10", `{"type":"number","exclusiveMinimum":-1,"exclusiveMaximum":10}`},
		{"inclusive range", 0, "", "gte=0,lte=3", `{"type":"integer","minimum":0,"maximum":3}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, _ := inputSchema(router.Parameter{Source: "json", WireType: reflect.TypeOf(tc.wire), Input: tc.input, Rules: tc.rules})
			raw, err := json.Marshal(s)
			require.NoError(t, err)
			require.JSONEq(t, tc.want, string(raw))
		})
	}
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
	budget := 1024
	raw, err := json.Marshal(responseSchema(reflect.TypeFor[response](), 0, &budget))
	require.NoError(t, err)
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
	budget := 2
	s := responseSchema(reflect.TypeFor[node](), 0, &budget)
	require.Zero(t, budget)
	raw, err := json.Marshal(s)
	require.NoError(t, err)
	require.JSONEq(t, `{"type":"object","properties":{"child":{"anyOf":[{},{"type":"null"}]}}}`, string(raw))
}
