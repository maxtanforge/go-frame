package healthhttp_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/maxtanforge/go-frame/health"
	"github.com/maxtanforge/go-frame/http/health"
	"github.com/stretchr/testify/require"
)

func TestBoundProbesRespectDrainAndMethod(t *testing.T) {
	c, err := health.New(health.Options{})
	require.NoError(t, err)
	c.SetReady(false)
	for _, tc := range []struct {
		name    string
		handler http.Handler
		method  string
		want    int
	}{
		{"custom liveness", healthhttp.NewLiveness(c), "GET", 200},
		{"custom readiness", healthhttp.NewReadiness(c), "GET", 503},
		{"head readiness", healthhttp.NewReadiness(c), "HEAD", 503},
		{"missing checker", healthhttp.NewLiveness(nil), "GET", 503},
		{"unsupported method", healthhttp.NewReadiness(c), "POST", 405},
		{"unbound path", healthhttp.New(c), "GET", 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			tc.handler.ServeHTTP(w, httptest.NewRequest(tc.method, "/custom-probe", nil))
			require.Equal(t, tc.want, w.Code)
			if tc.want == 405 {
				require.Equal(t, "GET, HEAD", w.Header().Get("Allow"))
			}
		})
	}
}
