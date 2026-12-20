package request_test

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/maxtanforge/go-frame/http/request"
	"github.com/maxtanforge/go-frame/pagination"
	"github.com/stretchr/testify/require"
)

func TestPageSources(t *testing.T) {
	for _, tc := range []struct {
		source      request.Source
		media, body string
		ok          bool
	}{
		{request.JSON, "application/json", `{}`, true},
		{request.JSON, "application/json", `{"size":null}`, false},
		{request.JSON, "application/json", `{"size":0}`, false},
		{request.Form, "application/x-www-form-urlencoded", "size=500", true},
		{request.Form, "application/x-www-form-urlencoded", "current=2", false},
	} {
		p, err := request.Prepare[pagination.Input](request.Options{Source: tc.source, Pagination: pagination.Policy{DefaultSize: 500, Limits: pagination.Limits{MaxSize: 500}}})
		require.NoError(t, err)
		r := httptest.NewRequest("POST", "/", strings.NewReader(tc.body))
		r.Header.Set("Content-Type", tc.media)
		in, _, err := p.Decode(httptest.NewRecorder(), r, nil)
		if !tc.ok {
			require.Error(t, err, tc.body)
			continue
		}
		require.NoError(t, err)
		w, err := in.Window()
		require.NoError(t, err)
		require.EqualValues(t, 500, w.Size())
	}
}
