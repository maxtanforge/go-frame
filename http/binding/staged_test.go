package binding_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/maxtanforge/go-frame/http/binding"
	"github.com/maxtanforge/go-frame/http/request"
	"github.com/maxtanforge/go-frame/validation"
	"github.com/stretchr/testify/require"
)

type uploadForm struct {
	Name string `form:"name" v:"required"`
}

func stagedRequest(t *testing.T, name string) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	m := multipart.NewWriter(&buf)
	for _, filename := range []string{"a.txt", "b.txt"} {
		part, err := m.CreateFormFile("file", filename)
		require.NoError(t, err)
		_, err = io.WriteString(part, filename)
		require.NoError(t, err)
	}
	if name != "" {
		require.NoError(t, m.WriteField("name", name))
	}
	require.NoError(t, m.Close())
	r := httptest.NewRequestWithContext(t.Context(), "POST", "/", &buf)
	r.Header.Set("Content-Type", m.FormDataContentType())
	return r
}

type elapsedUpload struct{ context.Context }

func (elapsedUpload) Deadline() (time.Time, bool) { return time.Unix(1, 0), true }

func TestElapsedUploadNeverCallsFormCallback(t *testing.T) {
	dir := t.TempDir()
	r := stagedRequest(t, "report").WithContext(elapsedUpload{t.Context()})
	opts := request.MultipartOptions{FileFields: []string{"file"}}
	called := false
	_, err := binding.WithStagedForm(httptest.NewRecorder(), r, dir, opts,
		func(context.Context, url.Values, []binding.StagedFile) (int, error) {
			called = true
			return 0, nil
		})
	require.False(t, called)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Empty(t, entries)
}

func TestStagedFilesCleanup(t *testing.T) {
	opts := binding.MultipartOptions{Upload: request.MultipartOptions{FileFields: []string{"file"}}}
	d, err := binding.PrepareMultipart[uploadForm](opts)
	require.NoError(t, err)
	saveErr := errors.New("storage unavailable")
	for _, tc := range []struct {
		name, field string
		want        error
	}{
		{"success", "report", nil},
		{"save failed", "report", saveErr},
		{"missing field after files", "", validation.ErrInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			keep := filepath.Join(dir, "keep")
			require.NoError(t, os.WriteFile(keep, []byte("keep"), 0600))
			called := false
			save := func(_ context.Context, form uploadForm, files []binding.StagedFile) (int, error) {
				called = true
				require.Equal(t, "report", form.Name)
				require.Len(t, files, 2)
				for i, file := range files {
					require.Equal(t, dir, filepath.Dir(file.Path))
					require.Equal(t, "file", file.Field)
					data, err := os.ReadFile(file.Path)
					require.NoError(t, err)
					require.Equal(t, file.Filename, string(data))
					require.EqualValues(t, len(data), file.Size)
					// Application changes must not redirect framework cleanup.
					files[i].Path = keep
				}
				return len(files), tc.want
			}
			n, err := binding.WithStagedFiles(httptest.NewRecorder(), stagedRequest(t, tc.field), d, dir, save)
			require.ErrorIs(t, err, tc.want)
			require.Equal(t, tc.field != "", called)
			if tc.want == nil {
				require.Equal(t, 2, n)
			}
			entries, err := os.ReadDir(dir)
			require.NoError(t, err)
			require.Len(t, entries, 1)
			require.Equal(t, "keep", entries[0].Name())
		})
	}
}

func TestStagingFailureSkipsSave(t *testing.T) {
	opts := binding.MultipartOptions{Upload: request.MultipartOptions{FileFields: []string{"file"}}}
	d, err := binding.PrepareMultipart[uploadForm](opts)
	require.NoError(t, err)
	save := func(context.Context, uploadForm, []binding.StagedFile) (int, error) {
		t.Fatal("save called before staging completed")
		return 0, nil
	}
	_, err = binding.WithStagedFiles(httptest.NewRecorder(), stagedRequest(t, "report"), d, "", save)
	require.ErrorIs(t, err, validation.ErrSchema)
	_, err = binding.WithStagedFiles(httptest.NewRecorder(), stagedRequest(t, "report"), d, filepath.Join(t.TempDir(), "missing"), save)
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestMultipartRejectsInvalidConfigurationBeforeReading(t *testing.T) {
	for _, opts := range [][]binding.MultipartOptions{
		{{}, {}},
		{{Upload: request.MultipartOptions{MaxFiles: -1}}},
	} {
		d, err := binding.PrepareMultipart[uploadForm](opts...)
		require.Error(t, err)
		require.Nil(t, d)
	}
	var d binding.MultipartDecoder[uploadForm]
	r := stagedRequest(t, "report")
	_, err := d.Decode(httptest.NewRecorder(), r, nil)
	require.ErrorIs(t, err, validation.ErrSchema)
	n, err := io.Copy(io.Discard, r.Body)
	require.NoError(t, err)
	require.Equal(t, r.ContentLength, n)
}
