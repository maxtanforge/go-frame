package request_test

import (
	"net/http/httptest"
	"testing"

	"github.com/maxtanforge/go-frame/http/request"
	"github.com/stretchr/testify/require"
)

func TestQueryRejectsMalformedText(t *testing.T) {
	type filter struct {
		Value string `query:"value"`
	}
	_, err := request.DecodeQuery("value=%FF", filter{})
	require.Error(t, err)
	d, err := request.Prepare[filter](request.Options{Source: request.Query})
	require.NoError(t, err)
	_, _, err = d.Decode(httptest.NewRecorder(), httptest.NewRequest("GET", "/?value=%FF", nil), nil)
	require.Error(t, err)
}
