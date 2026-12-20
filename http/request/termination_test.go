package request_test

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/maxtanforge/go-frame/http/request"
	"github.com/stretchr/testify/require"
)

func TestMissingMultipartFinalBoundary(t *testing.T) {
	for _, body := range []string{"", "--abc\r\nContent-Disposition: form-data; name=\"x\"\r\n\r\nvalue\r\n--abc\r\n"} {
		r := httptest.NewRequest("POST", "/", strings.NewReader(body))
		r.Header.Set("Content-Type", "multipart/form-data; boundary=abc")
		_, err := request.StreamMultipart(httptest.NewRecorder(), r, nil)
		require.Error(t, err)
	}
}
