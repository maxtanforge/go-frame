package document

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestQuoteAPI(t *testing.T) {
	api, spec, err := QuoteAPI()
	require.NoError(t, err)
	require.Contains(t, string(spec), `"status":{"enum":[0,1],"type":"integer"}`)
	require.Contains(t, string(spec), `"price":{"type":"string"}`)
	require.NotContains(t, string(spec), "invalid price")
	for _, tc := range []struct {
		raw  string
		code int
		want string
	}{
		{"12.50", 200, `"price":"12.50"`}, {`"12.50"`, 200, `"price":"12.50"`},
		{"0", 200, `"price":"0.00"`}, {"99999999.99", 200, `"price":"99999999.99"`},
		{`"invalid"`, 400, "金额无效"}, {"100000000", 400, "金额无效"}, {"0.123", 400, "金额最多保留两位小数"},
	} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/quotes/v1/preview", strings.NewReader(`{"price":`+tc.raw+`}`))
		r.Header.Set("Content-Type", "application/json")
		api.ServeHTTP(w, r)
		require.Equal(t, tc.code, w.Code, w.Body.String())
		require.Contains(t, w.Body.String(), tc.want)
		if tc.code == 400 {
			require.Contains(t, w.Body.String(), `"code":400`)
			require.Contains(t, string(spec), `"code":400,"message":"`+tc.want+`"`)
		}
	}
}
