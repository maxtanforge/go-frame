package protocols

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"testing"

	"github.com/maxtanforge/go-frame/http/binding"
	"github.com/maxtanforge/go-frame/http/request"
	"github.com/maxtanforge/go-frame/validation"
	"github.com/maxtanforge/go-frame/validation/tags"
	"github.com/stretchr/testify/require"
)

type panicUploadReader struct{ prefix []byte }

func (r *panicUploadReader) Read(p []byte) (int, error) {
	if len(r.prefix) == 0 {
		panic("upload reader failed")
	}
	n := copy(p, r.prefix)
	r.prefix = r.prefix[n:]
	return n, nil
}

func TestUploadClosesAndRemovesStagingAfterReaderPanic(t *testing.T) {
	dir := t.TempDir()
	h, err := NewUploadHandler(dir, func(context.Context, UploadInput, []binding.StagedFile) (any, error) {
		t.Fatal("save called for incomplete upload")
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// Headers are delivered first so the callback opens the staging file. The
	// following read panics while io.Copy is using that open file.
	body := &panicUploadReader{prefix: []byte("--test-boundary\r\nContent-Disposition: form-data; name=\"file\"; filename=\"input.txt\"\r\nContent-Type: application/octet-stream\r\n\r\npayload")}
	r := httptest.NewRequest("POST", "/", body)
	r.Header.Set("Content-Type", "multipart/form-data; boundary=test-boundary")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 500 {
		t.Fatalf("expected recovered panic, got %d", w.Code)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("staging remained after panic: %v %v", entries, err)
	}
}

func TestUploadCleanupAndValidation(t *testing.T) {
	for _, valid := range []bool{false, true} {
		dir := t.TempDir()
		called := false
		h, e := NewUploadHandler(dir, func(_ context.Context, in UploadInput, files []binding.StagedFile) (any, error) {
			called = true
			if in.Title != "report" || len(files) != 1 {
				t.Fatalf("%+v %v", in, files)
			}
			raw, e := os.ReadFile(files[0].Path)
			if e != nil || string(raw) != "data" || files[0].Size != 4 || files[0].Field != "file" {
				t.Fatalf("%q %v", raw, e)
			}
			files[0].Path = "" // Changing the public slice must not break cleanup.
			return struct{ Saved bool }{true}, nil
		})
		if e != nil {
			t.Fatal(e)
		}
		var b bytes.Buffer
		m := multipart.NewWriter(&b)
		f, _ := m.CreateFormFile("file", "../../unsafe.txt")
		_, _ = io.WriteString(f, "data")
		if valid {
			_ = m.WriteField("title", "report")
		}
		_ = m.Close()
		r := httptest.NewRequest("POST", "/", &b)
		r.Header.Set("Content-Type", m.FormDataContentType())
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if called != valid || valid && w.Code != 200 || !valid && w.Code != 400 {
			t.Fatalf("%d %v %s", w.Code, called, w.Body.String())
		}
		entries, e := os.ReadDir(dir)
		if e != nil || len(entries) != 0 {
			t.Fatalf("leftover files: %v %v", entries, e)
		}
	}
}

// A protocol adapter that chooses a DTO at startup can reuse the same staged
// files and translate decoder errors for a non-HTTP report.
func TestStagedFormDiagnostics(t *testing.T) {
	type input struct {
		Count int `form:"count"`
	}
	typ := reflect.TypeFor[input]()
	schema, err := request.PrepareType(typ, request.Options{Source: request.Form}, false)
	require.NoError(t, err)
	rules, err := tags.Prepare(typ, tags.Options{DefaultInputs: schema.DefaultInputs(""), Messages: map[string]string{"Count.type": "请填写数字"}})
	require.NoError(t, err)
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	require.NoError(t, writer.WriteField("count", "invalid"))
	file, err := writer.CreateFormFile("file", "input.txt")
	require.NoError(t, err)
	_, err = io.WriteString(file, "input")
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	req := httptest.NewRequest("POST", "/", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	dir := t.TempDir()
	_, err = binding.WithStagedForm(httptest.NewRecorder(), req, dir, request.MultipartOptions{FileFields: []string{"file"}}, func(_ context.Context, values url.Values, files []binding.StagedFile) (int, error) {
		dst := reflect.New(typ).Interface()
		states, err := schema.DecodeFormValuesInto(values, dst)
		var issues *validation.Errors
		if errors.As(err, &issues) && !errors.Is(err, validation.ErrSchema) {
			return 0, validation.NewErrors(rules.BindingIssues(issues, states)...)
		}
		if err != nil {
			return 0, err
		}
		return len(files), rules.Validate(dst, states)
	})
	var issues *validation.Errors
	require.ErrorAs(t, err, &issues)
	require.Equal(t, "请填写数字", issues.FirstMessage())
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Empty(t, entries)
}

func TestIndependentAttachmentPolicies(t *testing.T) {
	base := request.MultipartOptions{
		FileFields: []string{"file"},
		FileLimits: map[string]request.FileLimits{"file": {Min: 1}},
	}
	preview := base.Clone()
	preview.FileLimits["file"] = request.FileLimits{Max: 1, MaxBytes: 128 << 10, AllowedMediaTypes: []string{"image/png"}}
	require.NoError(t, preview.Validate())
	require.Equal(t, 1, base.FileLimits["file"].Min)
	require.Empty(t, base.FileLimits["file"].AllowedMediaTypes)
}
