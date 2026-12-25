package endpoint_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/maxtanforge/go-frame/http/binding"
	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/openapi"
	"github.com/maxtanforge/go-frame/http/request"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/stretchr/testify/require"
)

type attachment struct {
	router.Meta `method:"POST" path:"/{id}/attachment" operationId:"item.attach"`
	ID          int    `path:"id"`
	Title       string `form:"title" input:"trim" v:"required"`
}

func TestMultipartRoute(t *testing.T) {
	dir := t.TempDir()
	limits := request.MultipartOptions{FileFields: []string{"attachment"}, MaxFiles: 3, FileLimits: map[string]request.FileLimits{"attachment": {Min: 1, Max: 2}}, MaxFileBytes: 5, AllowedMediaTypes: []string{"application/octet-stream"}}
	g := endpoint.NewGroup("/items")
	calls, intercepts := 0, 0
	g.Intercept(func(next endpoint.Handler) endpoint.Handler {
		return func(ctx context.Context, in any) (any, error) { intercepts++; return next(ctx, in) }
	})
	method := func(_ context.Context, in *attachment, files []binding.StagedFile) (int, error) {
		calls++
		require.Equal(t, 42, in.ID)
		require.NotEmpty(t, in.Title)
		for _, f := range files {
			require.Equal(t, "attachment", f.Field)
			data, err := os.ReadFile(f.Path)
			require.NoError(t, err)
			require.Equal(t, "abc", string(data))
		}
		switch in.Title {
		case "panic":
			panic("sink panic")
		case "error":
			return 0, errors.New("private")
		}
		require.Equal(t, "abc", in.Title)
		return len(files), nil
	}
	upload := g.WithMultipart(dir, limits)
	clear(limits.FileLimits)
	limits.FileFields[0] = "other"
	limits.AllowedMediaTypes[0] = "text/plain"
	require.NoError(t, upload.Bind(method))
	group, err := g.Build()
	require.NoError(t, err)
	api, err := router.NewDeclared(slog.New(slog.DiscardHandler), router.DeclaredOptions{Groups: []router.Group{group}})
	require.NoError(t, err)
	spec, err := openapi.Generate(api, openapi.Options{Title: "Attachment", Version: "1", OperationIDs: []string{"item.attach"}, StrictResponses: true})
	require.NoError(t, err)
	require.True(t, json.Valid(spec))
	for _, part := range []string{"multipart/form-data", `"attachment":{"items":{"format":"binary","type":"string"},"maxItems":2,"minItems":1,"type":"array"}`, `"required":["title","attachment"]`} {
		require.Contains(t, string(spec), part)
	}
	require.NotContains(t, string(spec), dir)
	for _, tc := range []struct {
		title, field, content string
		count, status         int
		call                  bool
	}{
		{" abc ", "attachment", "abc", 2, 200, true},
		{" ", "attachment", "abc", 1, 400, false},
		{"abc", "other", "abc", 1, 400, false},
		{"abc", "attachment", "abc", 3, 413, false},
		{"abc", "attachment", "too big", 1, 413, false},
		{"abc", "attachment", "text", 0, 400, false},
		{"abc", "", "", -1, 400, false},
		{"error", "attachment", "abc", 1, 500, true},
		{"panic", "attachment", "abc", 1, 500, true},
	} {
		calls, intercepts = 0, 0
		var buf bytes.Buffer
		m := multipart.NewWriter(&buf)
		for i := 0; i < tc.count; i++ {
			part, err := m.CreateFormFile(tc.field, "test.txt")
			require.NoError(t, err)
			_, err = io.WriteString(part, tc.content)
			require.NoError(t, err)
		}
		if tc.count == 0 {
			require.NoError(t, m.WriteField(tc.field, tc.content))
		}
		require.NoError(t, m.WriteField("title", tc.title))
		require.NoError(t, m.Close())
		r := httptest.NewRequest("POST", "/items/v1/42/attachment?title=ignored", &buf)
		r.Header.Set("Content-Type", m.FormDataContentType())
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		require.Equal(t, tc.status, w.Code, w.Body.String())
		require.Equal(t, tc.call, calls == 1)
		require.Equal(t, calls, intercepts)
		if tc.status == 200 {
			require.Contains(t, w.Body.String(), `"data":2`)
		}
		require.NotContains(t, w.Body.String(), "private")
		files, err := os.ReadDir(dir)
		require.NoError(t, err)
		require.Empty(t, files)
	}
	r := httptest.NewRequest(http.MethodPost, "/items/v1/42/attachment", strings.NewReader("title=abc"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	api.ServeHTTP(w, r)
	require.Equal(t, 415, w.Code)
}

func TestMultipartDeclarationChecks(t *testing.T) {
	type only struct {
		router.Meta `method:"POST" path:"/file" operationId:"file.post"`
	}
	type bad struct {
		router.Meta `method:"POST" path:"/bad"`
		Name        string `json:"name"`
	}
	dir := t.TempDir()
	good := request.MultipartOptions{FileFields: []string{"file"}, MaxFiles: 1}
	post := func(context.Context, *only, []binding.StagedFile) error { return nil }
	require.Error(t, endpoint.NewGroup("/x").Bind(post))
	require.Error(t, endpoint.NewGroup("/x").WithMultipart("", good).Bind(post))
	require.Error(t, endpoint.NewGroup("/x").WithMultipart(dir, request.MultipartOptions{}).Bind(post))
	require.Error(t, endpoint.NewGroup("/x").WithMultipart(dir, good).Bind(func(context.Context, *only) error { return nil }))
	require.Error(t, endpoint.NewGroup("/x").WithMultipart(dir, good).Bind(func(context.Context, *bad, []binding.StagedFile) error { return nil }))
	require.Error(t, endpoint.NewGroup("/x").WithMultipart(dir, request.MultipartOptions{FileFields: []string{"title"}}).Bind(func(context.Context, *attachment, []binding.StagedFile) error { return nil }))
	root := endpoint.NewGroup("/x")
	require.NoError(t, root.WithMultipart(dir, good).Bind(post))
	group, err := root.Build()
	require.NoError(t, err)
	api, err := router.NewDeclared(nil, router.DeclaredOptions{Groups: []router.Group{group}})
	require.NoError(t, err)
	doc, err := openapi.Generate(api, openapi.Options{Title: "File", Version: "1", OperationIDs: []string{"file.post"}})
	require.NoError(t, err)
	require.Contains(t, string(doc), `"file":{"format":"binary","type":"string"}`)
}

func TestRejectInconsistentFileLimits(t *testing.T) {
	for _, limits := range []map[string]request.FileLimits{
		{"missing": {Min: 1}}, {"a": {Min: -1}}, {"a": {Min: 2, Max: 1}}, {"a": {Min: 2}, "b": {Min: 1}}, {"a": {Max: 3}},
	} {
		require.ErrorIs(t, (request.MultipartOptions{FileFields: []string{"a", "b"}, MaxFiles: 2, FileLimits: limits}).Validate(), request.ErrSchema)
	}
}
