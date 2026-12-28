package reports

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/stretchr/testify/require"
)

func TestDocumentedWriteErrors(t *testing.T) {
	failure := fmt.Errorf("private constraint: %w", ErrNameTaken)
	api, doc, err := NewWriteAPI(
		func(context.Context, *CreateReq) error { return failure },
		func(context.Context, *EditReq) error { return failure },
	)
	require.NoError(t, err)
	require.NotContains(t, string(doc), ErrNameTaken.Error())
	require.NotContains(t, string(doc), "private")
	var spec struct {
		Paths map[string]map[string]struct {
			Responses map[string]struct {
				Errors []struct {
					Code    int    `json:"code"`
					Message string `json:"message"`
				} `json:"x-business-errors"`
			} `json:"responses"`
		} `json:"paths"`
	}
	require.NoError(t, json.Unmarshal(doc, &spec))
	send := func(method, path, body string, status int) respond.Envelope {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		api.ServeHTTP(w, req)
		require.Equal(t, status, w.Code)
		require.NotContains(t, w.Body.String(), "private")
		var envelope respond.Envelope
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &envelope))
		require.Nil(t, envelope.Data)
		require.False(t, envelope.Success)
		return envelope
	}
	for _, test := range []struct{ method, path, template, body string }{
		{"POST", "create", "create", `{"name":"a","enabled":true}`},
		{"PATCH", "7", "{id}", `{"name":"a"}`},
	} {
		got := send(test.method, "/reports/v1/"+test.path, test.body, 409)
		codes := spec.Paths["/reports/v1/"+test.template][strings.ToLower(test.method)].Responses["409"].Errors
		require.Len(t, codes, 1)
		require.Equal(t, 40901, got.Code)
		require.Equal(t, "报表名称已存在", got.Message)
		require.Equal(t, codes[0].Code, got.Code)
		require.Equal(t, codes[0].Message, got.Message)
	}
	require.Equal(t, 400, send("POST", "/reports/v1/create", "{}", 400).Code)
	failure = errors.New("private failure")
	require.Equal(t, 500, send("PATCH", "/reports/v1/7", `{"rank":2}`, 500).Code)
}
