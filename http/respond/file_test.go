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
