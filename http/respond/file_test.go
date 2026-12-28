package respond_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/stretchr/testify/require"
)

type brokenBody struct {
	read   func([]byte) (int, error)
	closed atomic.Int32
}

func (b *brokenBody) Read(p []byte) (int, error) { return b.read(p) }
func (b *brokenBody) Close() error               { b.closed.Add(1); return nil }

func TestFileHeadSkipsReadAndClosesBody(t *testing.T) {
	b := &brokenBody{read: func([]byte) (int, error) {
		t.Fatal("HEAD must not read the file")
		return 0, io.ErrUnexpectedEOF
	}}
	rec := httptest.NewRecorder()
	err := respond.WriteFile(rec, httptest.NewRequest(http.MethodHead, "/", nil), respond.File{Name: "data.txt", Body: b})
	require.NoError(t, err)
	require.Equal(t, int32(1), b.closed.Load())
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Header().Get("Content-Disposition"), "data.txt")
	require.Empty(t, rec.Body.String())
}

func TestFileFailureBoundary(t *testing.T) {
	for _, part := range []string{"", "sent"} {
		b := &brokenBody{read: func(p []byte) (int, error) { return copy(p, part), io.ErrUnexpectedEOF }}
		var observed []respond.ErrorEvent
		policy := respond.ErrorPolicy{OnError: func(_ context.Context, ev respond.ErrorEvent) { observed = append(observed, ev) }}
		h := policy.Wrap(respond.Adapter(func(w http.ResponseWriter, r *http.Request) (any, error) {
			return nil, respond.WriteFile(w, r, respond.File{Name: "test.txt", Body: b})
		}))
		w := httptest.NewRecorder()
		serve := func() { h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil)) }
		if part == "" {
			serve()
		} else {
			require.PanicsWithValue(t, http.ErrAbortHandler, serve)
		}
		if b.closed.Load() != 1 || len(observed) != 1 || !errors.Is(observed[0].Err, io.ErrUnexpectedEOF) {
			t.Fatalf("closed=%d event=%v", b.closed.Load(), observed)
		}
		if part == "" {
			if w.Code != 500 || w.Header().Get("Content-Disposition") != "" || !strings.Contains(w.Body.String(), "traceId") {
				t.Fatal(w)
			}
		} else if w.Code != 200 || w.Body.String() != part || observed[0].Phase != "stream" {
			t.Fatal(w)
		}
	}
}

func TestFileCanceledDuringRead(t *testing.T) {
	reader, writer := io.Pipe()
	defer func() {
		if err := writer.Close(); err != nil {
			t.Error(err)
		}
	}()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan error, 1)
	go func() {
		result <- respond.WriteFile(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, "GET", "/", nil), respond.File{Name: "test", Body: reader})
	}()
	if _, err := writer.Write([]byte("first")); err != nil {
		t.Fatal(err)
	}
	cancel()
	select {
	case err := <-result:
		if err == nil {
			t.Fatal("missing cancellation")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("canceled transfer did not close reader")
	}
}

func TestGeneratedDownloadBoundary(t *testing.T) {
	for _, tc := range []struct {
		name   string
		method string
		data   string
		fail   bool
		status int
	}{
		{"empty", "GET", "", false, 200}, {"head", "HEAD", "unused", false, 200},
		{"success", "GET", "payload", false, 200}, {"early", "GET", "", true, 500},
		{"late", "GET", "partial", true, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			f := respond.GeneratedFile{Name: "data.txt", Write: func(_ context.Context, w io.Writer) error {
				called = true
				if _, err := io.WriteString(w, tc.data); err != nil {
					return err
				}
				if tc.fail {
					return errors.New("private generator failure")
				}
				return nil
			}}
			h := respond.Adapter(func(w http.ResponseWriter, r *http.Request) (any, error) { return nil, f.Send(w, r) })
			w := httptest.NewRecorder()
			run := func() { h.ServeHTTP(w, httptest.NewRequest(tc.method, "/", nil)) }
			if tc.name == "late" {
				require.PanicsWithValue(t, http.ErrAbortHandler, run)
			} else {
				run()
			}
			require.Equal(t, tc.method != "HEAD", called)
			require.Equal(t, tc.status, w.Code)
			if tc.status == 500 {
				require.Empty(t, w.Header().Get("Content-Disposition"))
				require.Contains(t, w.Body.String(), "traceId")
				require.NotContains(t, w.Body.String(), "private generator failure")
			} else {
				require.Contains(t, w.Header().Get("Content-Disposition"), "attachment")
				if tc.method == "HEAD" {
					require.Empty(t, w.Body.String())
				} else {
					require.Equal(t, tc.data, w.Body.String())
				}
			}
		})
	}
}

func TestGeneratedFileRequiresSource(t *testing.T) {
	f := respond.GeneratedFile{Name: "empty"}
	require.Error(t, f.Send(httptest.NewRecorder(), httptest.NewRequest("HEAD", "/", nil)))
	// Preserve the original comparable type for reader-backed downloads.
	var file respond.File
	require.True(t, file == (respond.File{}))
}

type shortDownload struct{ *httptest.ResponseRecorder }

func (shortDownload) Write(p []byte) (int, error) { return len(p) - 1, nil }

func TestDownloadPropagatesIgnoredTransportFailure(t *testing.T) {
	for _, cancelRequest := range []bool{false, true} {
		ctx, cancel := context.WithCancel(t.Context())
		req := httptest.NewRequestWithContext(ctx, "GET", "/", nil)
		rec := httptest.NewRecorder()
		var w http.ResponseWriter = rec
		if !cancelRequest {
			w = shortDownload{rec}
		}
		f := respond.GeneratedFile{Name: "export.txt", Write: func(_ context.Context, dst io.Writer) error {
			if cancelRequest {
				cancel()
			}
			_, _ = io.WriteString(dst, "content")
			return nil
		}}
		err := f.Send(w, req)
		cancel()
		if cancelRequest {
			require.ErrorIs(t, err, context.Canceled)
		} else {
			require.ErrorIs(t, err, io.ErrShortWrite)
		}
	}
}
