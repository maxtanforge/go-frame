package reports

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/maxtanforge/go-frame/http/openapi"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/stretchr/testify/require"
)

func TestWriteDTO(t *testing.T) {
	var format string
	var rank, priority int
	var codes []string
	var change ReportFields
	group, err := WriteRoutes(
		func(_ context.Context, r *CreateReq) error {
			format, rank = r.Format, r.Rank.ValueOr(10)
			priority, codes = r.Priority, r.Codes
			return nil
		},
		func(_ context.Context, r *EditReq) error {
			change = r.Body
			return nil
		},
	)
	require.NoError(t, err)
	api, err := router.NewDeclared(nil, router.DeclaredOptions{Groups: []router.Group{group}})
	require.NoError(t, err)
	send := func(method, path, body string, status int) string {
		t.Helper()
		req := httptest.NewRequest(method, "/reports/v1/"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		api.ServeHTTP(w, req)
		require.Equal(t, status, w.Code, body+" "+w.Body.String())
		var envelope respond.Envelope
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &envelope))
		if status == 400 {
			require.False(t, envelope.Success)
			require.Equal(t, 400, envelope.Code)
			require.Nil(t, envelope.Data)
			require.NotEmpty(t, envelope.Message)
		}
		return envelope.Message
	}
	require.Equal(t, "请填写报表名称", send("POST", "create", `{}`, 400))
	require.Equal(t, "请指定启用状态", send("POST", "create", `{"name":"A"}`, 400))
	require.Equal(t, "报表名称不能为空", send("POST", "create", `{"name":" ","enabled":true}`, 400))
	require.Equal(t, "排序必须是整数", send("POST", "create", `{"name":"A","enabled":true,"rank":"oops"}`, 400))
	require.Equal(t, "排序必须是整数", send("PATCH", "42", `{"rank":"oops"}`, 400))
	require.Equal(t, "请至少修改一个字段", send("PATCH", "42", `{}`, 400))
	for _, bad := range []string{`{"enabled":false}`, `{"name":"A","enabled":false,"rank":-1}`} {
		send("POST", "create", bad, 400)
	}
	send("POST", "create", `{"name":"A","enabled":false}`, 200)
	require.Equal(t, "csv", format)
	require.Equal(t, 10, rank)
	require.Equal(t, 10, priority)
	send("POST", "create", `{"name":"A","enabled":false,"priority":" 0 ","codes":[9007199254740993,"001"]}`, 200)
	require.Zero(t, priority)
	require.Equal(t, []string{"9007199254740993", "001"}, codes)
	require.Equal(t, "优先级格式不正确", send("POST", "create", `{"name":"A","enabled":true,"priority":"12abc"}`, 400))
	send("POST", "create", `{"name":"A","enabled":true,"rank":"0","format":"pdf"}`, 200)
	require.Equal(t, "pdf", format)
	require.Zero(t, rank)
	for _, raw := range []string{`null`, `" "`} {
		send("POST", "create", `{"name":"A","enabled":true,"format":`+raw+`}`, 200)
		require.Equal(t, "csv", format)
	}
	for _, bad := range []string{`{"name":" "}`, `{"enabled":null}`, `{"rank":-1}`, `{"format":"pdf"}`, `{"id":1}`} {
		send("PATCH", "42", bad, 400)
	}
	send("PATCH", "42", `{"enabled":false,"rank":0,"note":null}`, 200)
	require.False(t, change.Name.Present)
	require.True(t, change.Note.Present && change.Note.Null)
	require.False(t, change.Enabled.ValueOr(true))
	require.Zero(t, change.Rank.ValueOr(10))
	send("PATCH", "42", `{"note":""}`, 200)
	require.True(t, change.Note.Present && !change.Note.Null)
	require.Empty(t, change.Note.Value)
	require.False(t, change.Rank.Present)
	doc, err := openapi.Generate(api, openapi.Options{Title: "Reports", Version: "v1", IncludeEnums: true, ErrorEnvelope: true, OperationIDs: []string{"reports.create", "reports.edit"}})
	require.NoError(t, err)
	require.Contains(t, string(doc), `"enum":["csv","pdf"]`)
	require.NotContains(t, string(doc), `"maxLength":80`)
	require.Contains(t, string(doc), `"413":`)
	require.NotContains(t, string(doc), `"401":`)
	var spec struct {
		Paths map[string]map[string]struct {
			RequestBody struct {
				Content map[string]struct {
					Schema struct {
						Required   []string
						Properties map[string]struct{ Pattern string }
					}
				}
			}
		}
	}
	require.NoError(t, json.Unmarshal(doc, &spec))
	create := spec.Paths["/reports/v1/create"]["post"].RequestBody.Content["application/json"].Schema
	require.Equal(t, []string{"name", "enabled"}, create.Required)
	pattern := create.Properties["name"].Pattern
	require.NotEmpty(t, pattern)
	name := strings.Repeat("报", 80)
	require.Regexp(t, pattern, " "+name+" ")
	require.NotRegexp(t, pattern, name+"表")
	send("POST", "create", `{"name":" `+name+` ","enabled":true}`, 200)
	send("POST", "create", `{"name":"`+name+`表","enabled":true}`, 400)
	require.Empty(t, spec.Paths["/reports/v1/{id}"]["patch"].RequestBody.Content["application/json"].Schema.Required)
}
