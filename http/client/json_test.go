package httpclient

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/maxtanforge/go-frame/telemetry/trace"
	"github.com/stretchr/testify/require"
)

type countingReader struct{ read int }

func (r *countingReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = ' '
	}
	r.read += len(p)
	return len(p), nil
}

type failingReader struct{ err error }

func (r failingReader) Read([]byte) (int, error) { return 0, r.err }

func TestJSONDefaultBoundAndStatusDrainBounded(t *testing.T) {
	for _, status := range []int{200, 500} {
		reader := &countingReader{}
		b := &body{Reader: reader}
		d := doerFunc(func(*http.Request) (*http.Response, error) { return &http.Response{StatusCode: status, Body: b}, nil })
		err := DoJSON(context.Background(), d, "GET", "http://example.test", nil, nil)
		if err == nil || !b.closed {
			t.Fatal("expected bounded failure and closure")
		}
		want := 8 << 10 // 非 2xx 有界排空：保住 keep-alive，又不读无限错误体
		if status == 200 {
			want = (1 << 20) + 1
		}
		if reader.read != want {
			t.Fatalf("read %d, want %d", reader.read, want)
		}
	}
}

func TestJSONCleanupAndReadFailures(t *testing.T) {
	cause := errors.New("private data")
	for _, tc := range []struct {
		name   string
		reader io.Reader
		doErr  error
	}{{"read", failingReader{cause}, nil}, {"Do and response", strings.NewReader(""), cause}} {
		t.Run(tc.name, func(t *testing.T) {
			b := &body{Reader: tc.reader}
			d := doerFunc(func(*http.Request) (*http.Response, error) { return &http.Response{StatusCode: 200, Body: b}, tc.doErr })
			err := DoJSON(context.Background(), d, "GET", "http://example.test", nil, nil)
			if !errors.Is(err, cause) || strings.Contains(err.Error(), "private") || !b.closed {
				t.Fatal(err, b.closed)
			}
		})
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestClientDoJSONReturnsTypedResponse(t *testing.T) {
	type profile struct {
		Name string `json:"name"`
		Age  int    `json:"age"`
	}
	for _, tc := range []struct {
		name, response string
		status         int
		limit          int64
		closeErr       error
		want           profile
		stage          Stage
	}{
		{name: "success", response: `{"name":"frame","age":3}`, status: 200, want: profile{Name: "frame", Age: 3}},
		{name: "partial decode", response: `{"name":"frame","age":"invalid"}`, status: 200, stage: StageDecode},
		{name: "empty success", status: 204, stage: StageDecode},
		{name: "too large", response: `{"name":"frame"}`, status: 200, limit: 4},
		{name: "close failed", response: `{"name":"frame"}`, status: 200, closeErr: errors.New("close failed"), stage: StageClose},
		{name: "non-success status", response: `{"name":"private"}`, status: 502},
	} {
		t.Run(tc.name, func(t *testing.T) {
			responseBody := &body{Reader: strings.NewReader(tc.response), closeErr: tc.closeErr}
			client, err := New(Options{WrapTransport: func(http.RoundTripper) http.RoundTripper {
				return roundTripFunc(func(req *http.Request) (*http.Response, error) {
					require.Equal(t, "application/json", req.Header.Get("Accept"))
					return &http.Response{StatusCode: tc.status, Body: responseBody}, nil
				})
			}})
			require.NoError(t, err)
			t.Cleanup(client.CloseIdleConnections)
			got, err := client.DoJSON[profile](context.Background(), http.MethodGet, "http://example.test", nil, JSONOptions{MaxResponseBytes: tc.limit})
			require.Equal(t, tc.want, got)
			require.True(t, responseBody.closed)
			switch {
			case tc.limit > 0:
				require.ErrorIs(t, err, ErrResponseTooLarge)
			case tc.stage != "":
				var operation *OperationError
				require.ErrorAs(t, err, &operation)
				require.Equal(t, tc.stage, operation.Stage)
			case tc.status >= 400:
				var status *StatusError
				require.ErrorAs(t, err, &status)
				require.Equal(t, tc.status, status.StatusCode)
			default:
				require.NoError(t, err)
			}
		})
	}
}

func TestExplicitEmptyAndNoncanonicalTraceHeaders(t *testing.T) {
	c, _ := New(Options{})
	defer c.CloseIdleConnections()
	for _, name := range []string{"x-trace-id", "X-Trace-Id", "X-TRACE-ID"} {
		r, _ := http.NewRequestWithContext(trace.IntoContext(context.Background(), "from-context"), "GET", "http://example.test", nil)
		r.Header[name] = []string{""}
		c.client.Transport = roundTripFunc(func(sent *http.Request) (*http.Response, error) {
			if len(sent.Header) != 1 || sent.Header[name][0] != "" {
				t.Fatal("explicit header overwritten", sent.Header)
			}
			sent.Header.Set("Mutation", "private")
			return &http.Response{StatusCode: 200, Body: http.NoBody, Header: make(http.Header)}, nil
		})
		resp, err := c.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if r.Header.Get("Mutation") != "" {
			t.Fatal("header alias")
		}
	}
}

func TestJSONTypedNilBody(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		err    error
	}{
		{"success", 200, nil}, {"status", 500, nil}, {"transport", 0, io.ErrUnexpectedEOF},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := doerFunc(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: tc.status, Body: (*body)(nil)}, tc.err
			})
			var err error
			require.NotPanics(t, func() {
				err = DoJSON(t.Context(), d, http.MethodGet, "http://example.test", nil, nil)
			})
			require.Error(t, err)
			if tc.err != nil {
				require.ErrorIs(t, err, tc.err)
			} else if tc.status == 500 {
				var status *StatusError
				require.ErrorAs(t, err, &status)
				require.Equal(t, tc.status, status.StatusCode)
			}
		})
	}
}

type finalReader struct{ reads int }

func (r *finalReader) Read(p []byte) (int, error) {
	r.reads++
	if r.reads == 1 {
		return copy(p, "42"), io.EOF
	}
	return 0, io.EOF
}

func TestJSONStopsAtEOF(t *testing.T) {
	for _, output := range []any{nil, new(int)} {
		reader := &finalReader{}
		d := doerFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(reader)}, nil
		})
		require.NoError(t, DoJSON(t.Context(), d, http.MethodGet, "http://example.test", nil, output))
		require.Equal(t, 1, reader.reads)
	}
}

func TestNon2xxNilBodyReturnsStatusError(t *testing.T) {
	// 自定义 Doer 忘造 Body 是测试桩常见形态；非 2xx 必须仍返回 StatusError 而非 panic。
	d := doerFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 500}, nil
	})
	var status *StatusError
	require.NotPanics(t, func() {
		err := DoJSON(context.Background(), d, "GET", "http://example.test", nil, nil)
		errors.As(err, &status)
	})
	require.NotNil(t, status)
	require.Equal(t, 500, status.StatusCode)
}
