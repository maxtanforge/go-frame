package toolkit

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	httpclient "github.com/maxtanforge/go-frame/http/client"
)

// maxRawResponseBytes bounds non-JSON responses read into memory.
const maxRawResponseBytes = 1 << 20

// NewFetcher builds the owned outbound client; call CloseFetcher on shutdown.
// The client adds no application-level retries; onRequest observes every
// completed exchange (see httpclient.RequestEvent).
func NewFetcher(onRequest func(httpclient.RequestEvent)) (*httpclient.Client, error) {
	return httpclient.New(httpclient.Options{
		Timeout:         10 * time.Second,
		MaxConnsPerHost: 20,
		OnRequest:       onRequest,
	})
}

// CloseFetcher closes idle upstream connections on shutdown; active calls
// finish on their own.
func CloseFetcher(client *httpclient.Client) {
	client.CloseIdleConnections()
}

// GetJSON calls a JSON endpoint. Non-2xx statuses surface as StatusError and
// are re-mapped to a public-safe message without the upstream body.
func GetJSON[T any](ctx context.Context, client *httpclient.Client, url string) (T, error) {
	result, err := client.DoJSON[T](ctx, http.MethodGet, url, nil)
	var status *httpclient.StatusError
	if errors.As(err, &status) {
		return result, fmt.Errorf("upstream returned status %d", status.StatusCode)
	}
	return result, err
}

// Fetch reads and closes a successful raw response of up to 1 MiB.
// Larger bodies return httpclient.ErrResponseTooLarge. Redirects
// arrive as the 3xx response and are reported like any other non-2xx status.
func Fetch(ctx context.Context, client *httpclient.Client, url string) (body []byte, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, &httpclient.OperationError{Stage: httpclient.StageRequest, Err: err}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, resp.Body.Close()) }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &httpclient.StatusError{StatusCode: resp.StatusCode}
	}
	body, err = io.ReadAll(io.LimitReader(resp.Body, maxRawResponseBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxRawResponseBytes {
		return nil, httpclient.ErrResponseTooLarge
	}
	return body, nil
}
