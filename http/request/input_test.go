package request_test

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/maxtanforge/go-frame/http/request"
	"github.com/maxtanforge/go-frame/optional"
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

	body := `{"code":9007199254740993,"price":1.20,"size":"  ","sort":null,"when":"2024-02-29"}`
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
	for _, raw := range []string{`{"code":1.2}`, `{"size":"1e1"}`, `{"size":"128"}`, `{"size":"12xyz"}`, `{"flag":null}`, `{"size":1,"size":2}`, `{"when":"2023-02-29"}`, `{"price":true}`, `{"extra":1}`} {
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
	for query, want := range map[string]int{"": 1, "?page=+": 1, "?page=0": 0, "?page=+2+": 2} {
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
