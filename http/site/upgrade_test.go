package site_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/http/site"
	"github.com/stretchr/testify/require"
)

// A real upgrade passes through the site's API dispatch and router wrappers.
// The fixed handshake is a test fixture, not a WebSocket server implementation.
func TestUpgradeThroughSharedListener(t *testing.T) {
	const accept = "s3pPLMBiTxaQ9kYGzzhZRbK+xOo="
	finished := make(chan error, 1)
	upgrade := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Upgrade") != "websocket" || r.Header.Get("Sec-WebSocket-Key") != "dGhlIHNhbXBsZSBub25jZQ==" {
			http.Error(w, "upgrade headers missing", http.StatusBadRequest)
			return
		}
		conn, rw, err := http.NewResponseController(w).Hijack()
		if err != nil {
			finished <- err
			return
		}
		defer func() { finished <- conn.Close() }()
		if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
			t.Error(err)
			return
		}
		if _, err := rw.WriteString("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Accept: " + accept + "\r\n\r\n\x81\x02ok"); err != nil {
			t.Error(err)
			return
		}
		if err := rw.Flush(); err != nil {
			t.Error(err)
		}
	})
	api, err := router.NewDeclared(nil, router.DeclaredOptions{Routes: []router.Route{{Method: "GET", Path: "/api/ws", Handler: upgrade}}})
	require.NoError(t, err)
	h, err := site.New(site.Options{API: api, Site: http.NotFoundHandler(), Prefixes: []string{"/api"}})
	require.NoError(t, err)
	srv := httptest.NewServer(h)
	defer srv.Close()
	client := srv.Client()
	client.Timeout = 5 * time.Second
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/api/ws", nil)
	require.NoError(t, err)
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Sec-WebSocket-Version", "13")
	req.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer func() { require.NoError(t, resp.Body.Close()) }()
	require.Equal(t, 101, resp.StatusCode)
	require.Equal(t, accept, resp.Header.Get("Sec-WebSocket-Accept"))
	frame := make([]byte, 4)
	_, err = io.ReadFull(resp.Body, frame)
	require.NoError(t, err)
	require.Equal(t, "\x81\x02ok", string(frame))
	require.NoError(t, <-finished)
}
