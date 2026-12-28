package request

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/maxtanforge/go-frame/http/httperror"
	"github.com/stretchr/testify/require"
)

func uploadRequest(t *testing.T, content string) (*bytes.Buffer, string) {
	t.Helper()
	var body bytes.Buffer
	m := multipart.NewWriter(&body)
	if err := m.WriteField("name", "test"); err != nil {
		t.Fatal(err)
	}
	f, err := m.CreateFormFile("file", "input.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = io.WriteString(f, content); err != nil {
		t.Fatal(err)
	}
	if err = m.Close(); err != nil {
		t.Fatal(err)
	}
	return &body, m.FormDataContentType()
}

type uploadDeadline struct {
	context.Context
	at time.Time
}

func (c uploadDeadline) Deadline() (time.Time, bool) { return c.at, true }

func TestMultipartDeadlineDuringCallback(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		body, media := uploadRequest(t, "hello")
		ctx := uploadDeadline{t.Context(), time.Now().Add(time.Second)}
		r := httptest.NewRequestWithContext(ctx, "POST", "/", body)
		r.Header.Set("Content-Type", media)
		called := false
		values, err := StreamMultipart(httptest.NewRecorder(), r, func(ctx context.Context, u Upload) error {
			called = true
			time.Sleep(2 * time.Second)
			require.NoError(t, ctx.Err())
			_, readErr := io.ReadAll(u.Reader)
			require.ErrorIs(t, readErr, context.DeadlineExceeded)
			return nil
		}, MultipartOptions{FileFields: []string{"file"}})
		require.True(t, called)
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.Nil(t, values)
	})
}

func TestMultipartWholeBodyLimitWithReadingCallback(t *testing.T) {
	b, media := uploadRequest(t, strings.Repeat("x", 8192))
	r := httptest.NewRequest("POST", "/", b)
	r.Header.Set("Content-Type", media)
	_, err := StreamMultipart(httptest.NewRecorder(), r, func(_ context.Context, u Upload) error { _, e := io.Copy(io.Discard, u.Reader); return e }, MultipartOptions{MaxBytes: 1024, FileFields: []string{"file"}})
	var h *httperror.Error
	if !errors.As(err, &h) || h.Status != 413 {
		t.Fatalf("expected 413, got %v", err)
	}
}

func TestMultipartBoundsAndCancellation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		o      MultipartOptions
		status int
	}{
		{"field", MultipartOptions{FileFields: []string{"file"}, MaxFieldBytes: 2}, 413},
		{"parts", MultipartOptions{FileFields: []string{"file"}, MaxParts: 1}, 413},
		{"type", MultipartOptions{FileFields: []string{"file"}, AllowedMediaTypes: []string{"image/png"}}, 415},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, media := uploadRequest(t, "hello")
			r := httptest.NewRequest("POST", "/", b)
			r.Header.Set("Content-Type", media)
			_, err := StreamMultipart(httptest.NewRecorder(), r, func(context.Context, Upload) error { return nil }, tc.o)
			var h *httperror.Error
			if !errors.As(err, &h) || h.Status != tc.status {
				t.Fatal(err)
			}
		})
	}
	b, media := uploadRequest(t, "hello")
	r := httptest.NewRequest("POST", "/", b)
	r.Header.Set("Content-Type", media)
	ctx, cancel := context.WithCancel(r.Context())
	cancel()
	r = r.WithContext(ctx)
	_, err := StreamMultipart(httptest.NewRecorder(), r, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestMultipartTrailingBodyLimit(t *testing.T) {
	b, media := uploadRequest(t, "hello")
	limit := int64(b.Len() + 4)
	b.WriteString(strings.Repeat("x", 8192))
	r := httptest.NewRequest("POST", "/", b)
	r.Header.Set("Content-Type", media)
	_, err := StreamMultipart(httptest.NewRecorder(), r, func(context.Context, Upload) error { return nil }, MultipartOptions{MaxBytes: limit, FileFields: []string{"file"}})
	var h *httperror.Error
	if !errors.As(err, &h) || h.Status != 413 {
		t.Fatal(err)
	}
}
func TestStreamMultipart(t *testing.T) {
	b, media := uploadRequest(t, "hello")
	r := httptest.NewRequest("POST", "/?name=wrong", b)
	r.Header.Set("Content-Type", media)
	var got string
	fields, err := StreamMultipart(httptest.NewRecorder(), r, func(_ context.Context, u Upload) error {
		if u.Field != "file" || u.Filename != "input.txt" {
			t.Fatalf("%+v", u)
		}
		raw, e := io.ReadAll(u.Reader)
		got = string(raw)
		return e
	}, MultipartOptions{FileFields: []string{"file"}})
	if err != nil || got != "hello" || fields.Get("name") != "test" {
		t.Fatalf("%v %q %v", fields, got, err)
	}
}
func TestMultipartLimitsEvenUnreadFile(t *testing.T) {
	for _, read := range []bool{false, true} {
		b, media := uploadRequest(t, "toolong")
		r := httptest.NewRequest("POST", "/", b)
		r.Header.Set("Content-Type", media)
		_, err := StreamMultipart(httptest.NewRecorder(), r, func(_ context.Context, u Upload) error {
			if read {
				_, e := io.Copy(io.Discard, u.Reader)
				return e
			}
			return nil
		}, MultipartOptions{FileFields: []string{"file"}, MaxFileBytes: 3})
		var h *httperror.Error
		if !errors.As(err, &h) || h.Status != 413 {
			t.Fatalf("%v", err)
		}
	}
}
func TestMultipartCallbackError(t *testing.T) {
	b, media := uploadRequest(t, "hello")
	r := httptest.NewRequest("POST", "/", b)
	r.Header.Set("Content-Type", media)
	want := errors.New("storage unavailable")
	_, err := StreamMultipart(httptest.NewRecorder(), r, func(context.Context, Upload) error { return want }, MultipartOptions{FileFields: []string{"file"}})
	if !errors.Is(err, want) {
		t.Fatal(err)
	}
}

func TestMultipartTruncatedFileIsClientError(t *testing.T) {
	for _, swallow := range []bool{false, true} {
		b, media := uploadRequest(t, "hello")
		raw := b.Bytes()
		raw = raw[:len(raw)-20]
		r := httptest.NewRequest("POST", "/", bytes.NewReader(raw))
		r.Header.Set("Content-Type", media)
		_, err := StreamMultipart(httptest.NewRecorder(), r, func(_ context.Context, u Upload) error {
			_, e := io.Copy(io.Discard, u.Reader)
			if swallow {
				return nil
			}
			return e
		}, MultipartOptions{FileFields: []string{"file"}})
		var h *httperror.Error
		if !errors.As(err, &h) || h.Status != 400 {
			t.Fatalf("swallow=%v got %v", swallow, err)
		}
	}
}
func TestMultipartRejectsUnregisteredFile(t *testing.T) {
	b, media := uploadRequest(t, "hello")
	r := httptest.NewRequest("POST", "/", b)
	r.Header.Set("Content-Type", media)
	called := false
	_, err := StreamMultipart(httptest.NewRecorder(), r, func(context.Context, Upload) error { called = true; return nil })
	if err == nil || called {
		t.Fatalf("called=%v err=%v", called, err)
	}
}

func TestMultipartInvalidText(t *testing.T) {
	var body bytes.Buffer
	m := multipart.NewWriter(&body)
	if err := m.WriteField("name", "\xff"); err != nil {
		t.Fatal(err)
	}
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "/", &body)
	r.Header.Set("Content-Type", m.FormDataContentType())
	if _, err := StreamMultipart(httptest.NewRecorder(), r, nil); err == nil {
		t.Fatal("accepted non-UTF8 field")
	}
}

func TestFileFieldLimits(t *testing.T) {
	const media = "application/octet-stream"
	for _, tc := range []struct {
		name, filename, body string
		limit                FileLimits
		status               int
	}{
		{"placeholder", "", "", FileLimits{Min: 1}, 400},
		{"optional placeholder", "", "", FileLimits{}, 0},
		{"missing filename", "", "x", FileLimits{AllowEmpty: true}, 400},
		{"empty named", "x", "", FileLimits{Min: 1}, 400},
		{"explicit empty", "x", "", FileLimits{AllowEmpty: true, Min: 1}, 0},
		{"field size", "x", "123", FileLimits{MaxBytes: 2}, 413},
		{"field MIME", "x", "12", FileLimits{AllowedMediaTypes: []string{"image/png"}}, 415},
		{"exact size", "x", "12", FileLimits{MaxBytes: 2, AllowedMediaTypes: []string{media}}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			m := multipart.NewWriter(&buf)
			part, err := m.CreateFormFile("file", tc.filename)
			require.NoError(t, err)
			_, err = io.WriteString(part, tc.body)
			require.NoError(t, err)
			require.NoError(t, m.Close())
			r := httptest.NewRequest("POST", "/", &buf)
			r.Header.Set("Content-Type", m.FormDataContentType())
			opts := MultipartOptions{FileFields: []string{"file"}, FileLimits: map[string]FileLimits{"file": tc.limit}}
			snapshot := opts.Clone()
			clear(tc.limit.AllowedMediaTypes)
			clear(opts.FileLimits)
			_, err = StreamMultipart(httptest.NewRecorder(), r, func(context.Context, Upload) error {
				require.NotEmpty(t, tc.filename)
				return nil
			}, snapshot)
			if tc.status == 0 {
				require.NoError(t, err)
				return
			}
			var status *httperror.Error
			require.ErrorAs(t, err, &status)
			require.Equal(t, tc.status, status.Status)
		})
	}
	for _, bad := range []FileLimits{{MaxBytes: 3}, {MaxBytes: -1}, {AllowedMediaTypes: []string{"image/png"}}, {AllowedMediaTypes: []string{"not-media"}}} {
		require.ErrorIs(t, (MultipartOptions{FileFields: []string{"file"}, MaxFileBytes: 2, AllowedMediaTypes: []string{media}, FileLimits: map[string]FileLimits{"file": bad}}).Validate(), ErrSchema)
	}
}

func BenchmarkStreamMultipart(b *testing.B) {
	var buf bytes.Buffer
	m := multipart.NewWriter(&buf)
	part, err := m.CreateFormFile("file", "x.bin")
	require.NoError(b, err)
	_, err = part.Write(make([]byte, 4096))
	require.NoError(b, err)
	require.NoError(b, m.Close())
	opts := MultipartOptions{FileFields: []string{"file"}, FileLimits: map[string]FileLimits{"file": {Min: 1, Max: 1, MaxBytes: 4096}}}
	r := httptest.NewRequest("POST", "/", nil)
	r.Header.Set("Content-Type", m.FormDataContentType())
	w := httptest.NewRecorder()
	read := func(_ context.Context, u Upload) error { _, e := io.Copy(io.Discard, u.Reader); return e }
	b.ReportAllocs()
	b.SetBytes(4096)
	for b.Loop() {
		r.Body = io.NopCloser(bytes.NewReader(buf.Bytes()))
		if _, err := StreamMultipart(w, r, read, opts); err != nil {
			b.Fatal(err)
		}
	}
}
