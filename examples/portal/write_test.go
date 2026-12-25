package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/maxtanforge/go-frame/http/binding"
	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/openapi"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/optional"
	"github.com/maxtanforge/go-frame/validation"
	"github.com/maxtanforge/go-frame/validation/tags"
	"github.com/stretchr/testify/require"
)

// ReportFields holds only fields that clients may change.
type ReportFields struct {
	Name    optional.Field[string] `json:"name" label:"报表名称" input:"trim" v:"required,max=80"`
	Enabled optional.Field[bool]   `json:"enabled" label:"启用状态" msg:"请指定启用状态"`
	Rank    optional.Field[int]    `json:"rank" input:"accept=string" v:"gte=0"`
	Note    optional.Field[string] `json:"note" nullable:"true" input:"trim"`
}

type createReport struct {
	router.Meta  `method:"POST" path:"/create" operationId:"reports.create"`
	ReportFields `present:"Name,Enabled"`
	Priority     int      `json:"priority" label:"优先级" input:"trim,empty=omit,null=omit,accept=string" d:"10" v:"gte=0,lte=100"`
	Codes        []string `json:"codes" input:"accept=integer"`
	Format       string   `json:"format" input:"trim,empty=omit,null=omit" d:"csv" v:"oneof=csv pdf"`
}

type editReport struct {
	router.Meta `method:"PATCH" path:"/{id}" operationId:"reports.edit"`
	ID          int `path:"id" v:"gt=0"`
	Body        ReportFields
}

func (r *editReport) Validate(c *validation.Context) {
	if !c.AnyPresent("Body.Name", "Body.Enabled", "Body.Rank", "Body.Note") {
		c.Add("", "empty", "请至少修改一个字段")
	}
}

func TestWriteDTO(t *testing.T) {
	var format string
	var rank, priority int
	var codes []string
	var change ReportFields
	g := endpoint.NewGroup("/reports").Binding(binding.Options{Validation: tags.Options{Messages: map[string]string{
		"ReportFields.Name.present": "请填写报表名称",
		"ReportFields.Rank.type":    "排序必须是整数",
		"Body.Rank.type":            "排序必须是整数",
	}}})
	require.NoError(t, g.BindMethods(
		func(_ context.Context, r *createReport) error {
			format, rank = r.Format, r.Rank.ValueOr(10)
			priority, codes = r.Priority, r.Codes
			return nil
		},
		func(_ context.Context, r *editReport) error {
			change = r.Body
			return nil
		},
	))
	group, err := g.Build()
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
	require.Contains(t, string(doc), `"maxLength":80`)
	require.Contains(t, string(doc), `"413":`)
	require.NotContains(t, string(doc), `"401":`)
	var spec struct {
		Paths map[string]map[string]struct {
			RequestBody struct {
				Content map[string]struct {
					Schema struct{ Required []string }
				}
			}
		}
	}
	require.NoError(t, json.Unmarshal(doc, &spec))
	require.Equal(t, []string{"name", "enabled"}, spec.Paths["/reports/v1/create"]["post"].RequestBody.Content["application/json"].Schema.Required)
	require.Empty(t, spec.Paths["/reports/v1/{id}"]["patch"].RequestBody.Content["application/json"].Schema.Required)
}
