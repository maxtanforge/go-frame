package request

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/maxtanforge/go-frame/optional"
	"github.com/stretchr/testify/require"
)

type codeNumber int

func (c *codeNumber) UnmarshalText(b []byte) error {
	if string(b) != "ok" {
		return errors.New("internal error")
	}
	*c = 1
	return nil
}

func TestExplicitTextBinding(t *testing.T) {
	type input struct {
		Code optional.Field[codeNumber] `json:"code" input:"trim,text" nullable:"true"`
	}
	p, err := Prepare[input](Options{Source: JSON})
	require.NoError(t, err)
	for _, tc := range []struct {
		json          string
		present, null bool
		value         codeNumber
		invalid       bool
	}{
		{`{"code":" ok "}`, true, false, 1, false},
		{`{"code":null}`, true, true, 0, false},
		{`{}`, false, false, 0, false},
		{`{"code":1}`, false, false, 0, true},
		{`{"code":"bad"}`, false, false, 0, true},
	} {
		r := httptest.NewRequest("POST", "/", strings.NewReader(tc.json))
		r.Header.Set("Content-Type", "application/json")
		out, _, err := p.Decode(httptest.NewRecorder(), r, nil)
		if tc.invalid {
			require.Error(t, err)
			require.NotContains(t, err.Error(), "internal error")
			continue
		}
		require.NoError(t, err)
		require.Equal(t, optional.Field[codeNumber]{Value: tc.value, Present: tc.present, Null: tc.null}, out.Code)
	}
	_, err = Prepare[struct {
		X int `input:"text"`
	}](Options{Source: Query})
	require.Error(t, err)
	_, err = Prepare[struct {
		X codeNumber `input:"text" d:"ok"`
	}](Options{Source: Query})
	require.Error(t, err)
}
