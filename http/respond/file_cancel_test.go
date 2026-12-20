package respond_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/maxtanforge/go-frame/http/respond"
)

type cancelEOFStream struct {
	closed chan struct{}
	first  bool
	cancel context.CancelFunc
}

func (r *cancelEOFStream) Close() error { close(r.closed); return nil }
func (r *cancelEOFStream) Read(p []byte) (int, error) {
	if !r.first {
		r.first = true
		return copy(p, "partial"), nil
	}
	r.cancel()
	<-r.closed
	return 0, io.EOF
}
func TestCancellationEOFAbortsDownload(t *testing.T) {
	s := httptest.NewServer(respond.Adapter(func(w http.ResponseWriter, req *http.Request) (any, error) {
		ctx, cancel := context.WithCancel(req.Context())
		defer cancel()
		b := &cancelEOFStream{closed: make(chan struct{}), cancel: cancel}
		return nil, respond.WriteFile(w, req.WithContext(ctx), respond.File{Name: "a.txt", Body: b})
	}))
	defer s.Close()
	c := s.Client()
	c.Timeout = 2 * time.Second
	r, e := c.Get(s.URL)
	if e != nil {
		if !errors.Is(e, io.EOF) {
			t.Fatal(e)
		}
		return
	}
	defer func() { _ = r.Body.Close() }()
	v, e := io.ReadAll(r.Body)
	t.Logf("HTTP=%d body=%q readErr=%v", r.StatusCode, v, e)
	if e == nil && r.StatusCode == 200 {
		t.Fatal("cancellation caused early EOF but net/http completed the download")
	}
}
