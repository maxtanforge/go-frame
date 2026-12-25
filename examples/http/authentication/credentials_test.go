package authenticated_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/maxtanforge/go-frame/auth/principal"
	example "github.com/maxtanforge/go-frame/examples/http/authentication"
	"github.com/maxtanforge/go-frame/telemetry/operation"
	"github.com/stretchr/testify/require"
)

var subject = principal.Principal{ID: "42", Name: "Ada"}

// newCredentials stands in for keys loaded from a secret store.
func newCredentials(t *testing.T) example.Credentials {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	encryption := make([]byte, 32)
	_, err = rand.Read(encryption)
	require.NoError(t, err)
	credentials, err := example.NewCredentials("example", "api", "sign-1", "enc-1", key, encryption, 5*time.Minute)
	require.NoError(t, err)
	return credentials
}

func bearer(t *testing.T, credentials example.Credentials) *http.Request {
	t.Helper()
	issued, err := credentials.Issue(context.Background(), subject)
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+issued.AccessToken)
	return req
}

func TestCredentialsIssueTokensTheVerifierAccepts(t *testing.T) {
	credentials := newCredentials(t)
	issued, err := credentials.Issue(context.Background(), subject)
	require.NoError(t, err)
	require.Equal(t, "Bearer", issued.TokenType)
	identity, err := credentials.Verifier.Verify(context.Background(), issued.AccessToken)
	require.NoError(t, err)
	require.Equal(t, subject.ID, identity.ID)
	require.Equal(t, "example", identity.Issuer)
	require.NotEmpty(t, identity.TokenID, "每次签发都带唯一 jti")

	// A subject that cannot be issued is a caller bug, not a rejected credential.
	_, err = credentials.Issue(context.Background(), principal.Principal{})
	require.Error(t, err)
	require.False(t, errors.Is(err, principal.ErrUnauthenticated), "invalid principal must not map to 401")
}

func TestOpenHandlerServesAnonymousAndAuthenticatedCallers(t *testing.T) {
	credentials := newCredentials(t)
	quiet := slog.New(slog.NewJSONHandler(io.Discard, nil))
	h, err := example.NewOpenHandler(quiet, credentials.Verifier)
	require.NoError(t, err)

	whoami := httptest.NewRecorder()
	h.ServeHTTP(whoami, httptest.NewRequest(http.MethodGet, "/whoami", nil))
	require.Equal(t, http.StatusOK, whoami.Code)
	require.Contains(t, whoami.Body.String(), `"authenticated":false`)

	private := httptest.NewRecorder()
	h.ServeHTTP(private, httptest.NewRequest(http.MethodGet, "/private", nil))
	require.Equal(t, http.StatusUnauthorized, private.Code, "Middleware rejects a request without a credential")

	request := bearer(t, credentials)
	request.URL.Path = "/whoami"
	whoami = httptest.NewRecorder()
	h.ServeHTTP(whoami, request)
	require.Contains(t, whoami.Body.String(), `"authenticated":true`)
	require.Contains(t, whoami.Body.String(), `"id":"42"`)

	request = bearer(t, credentials)
	request.URL.Path = "/private"
	private = httptest.NewRecorder()
	h.ServeHTTP(private, request)
	require.Equal(t, http.StatusOK, private.Code)
	require.Contains(t, private.Body.String(), `"id":"42"`)
}

func TestCatalogAndMatchedPolicyDescribeDeclarations(t *testing.T) {
	credentials := newCredentials(t)
	var events []operation.Event
	var logs bytes.Buffer
	h, err := example.NewHandler(slog.New(slog.NewJSONHandler(io.Discard, nil)), credentials.Verifier, operation.SinkFunc(func(_ context.Context, e operation.Event) error {
		events = append(events, e)
		return nil
	}))
	require.NoError(t, err)

	// The startup catalog states which endpoints are public before traffic arrives.
	example.LogCatalog(slog.New(slog.NewJSONHandler(&logs, nil)), h)
	for path, public := range map[string]string{"/public/info": "true", "/me": "false"} {
		line := findLine(t, logs.String(), `"path":"`+path+`"`)
		require.Contains(t, line, `"public":`+public, path)
	}

	// The matched declaration and the custom fields reach the handler and the event.
	request := bearer(t, credentials)
	request.URL.Path = "/me"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, request)
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `"action":"profile.read"`)
	require.NotEmpty(t, events)
	require.Equal(t, map[string]any{"caller_kind": "token"}, events[len(events)-1].Fields)
}

func findLine(t *testing.T, logs, needle string) string {
	t.Helper()
	for _, line := range strings.Split(logs, "\n") {
		if strings.Contains(line, needle) {
			return line
		}
	}
	t.Fatalf("no log line contains %s", needle)
	return ""
}
