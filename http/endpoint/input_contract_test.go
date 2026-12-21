package endpoint_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/maxtanforge/go-frame/http/binding"
	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/request"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/validation"
	"github.com/stretchr/testify/require"
)

func TestTimeDefaults(t *testing.T) {
	type search struct {
		router.Meta `method:"GET" path:"/search"`
		Day         time.Time  `query:"day" input:"time=date" d:"2024-02-29" v:"required"`
		At          *time.Time `query:"at" input:"time=datetime" d:"2026-01-02 03:04:05"`
		From        time.Time  `query:"from" input:"time=rfc3339" d:"2026-01-02T03:04:05Z"`
		Until       time.Time  `query:"until" d:"1000"`
	}
	loc := time.FixedZone("local", 8*3600)
	opts := binding.Options{Limits: request.Options{Location: loc}}
	fn := func(_ context.Context, in *search) (*string, error) {
		require.NotNil(t, in.At)
		require.Equal(t, time.Date(2026, 1, 2, 3, 4, 5, 0, loc), *in.At)
		require.Equal(t, time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), in.From)
		require.EqualValues(t, 1000, in.Until.UnixMilli())
		day := in.Day.Format(time.RFC3339)
		return &day, nil
	}
	direct, err := binding.Query(fn, opts)
	require.NoError(t, err)
	api := buildAPI(t, endpoint.NewGroup("/api").Binding(opts), fn, nil)
	for query, want := range map[string]string{"": "2024-02-29", "?day=2026-01-02": "2026-01-02"} {
		for _, serve := range []http.Handler{direct, api} {
			w := httptest.NewRecorder()
			serve.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/search"+query, nil))
			require.Equal(t, 200, w.Code)
			require.Contains(t, w.Body.String(), want+"T00:00:00+08:00")
		}
	}
}

func TestSplitInputIssueOrder(t *testing.T) {
	type edit struct {
		router.Meta `method:"PUT" path:"/{id}"`
		ID          int `path:"id" v:"gte=1" label:"编号"`
		Body        struct {
			Name string `json:"name" v:"required" label:"名称"`
		}
	}
	type search struct {
		router.Meta `method:"GET" path:"/{id}"`
		Name        string `query:"name" v:"required" label:"名称"`
		ID          int    `path:"id" v:"gte=1" label:"编号"`
	}
	for _, tc := range []struct {
		method      string
		fn          any
		media, body string
	}{
		{"PUT", func(context.Context, *edit) error { return nil }, "application/json", "{}"},
		{"GET", func(context.Context, *search) error { return nil }, "", ""},
	} {
		t.Run(tc.method, func(t *testing.T) {
			var observed error
			api := buildAPI(t, endpoint.NewGroup("/api"), tc.fn, &respond.ErrorPolicy{OnError: func(_ context.Context, e respond.ErrorEvent) { observed = e.Err }})
			for _, id := range []string{"0", "bad"} {
				t.Run(id, func(t *testing.T) {
					observed = nil
					w := httptest.NewRecorder()
					req := httptest.NewRequest(tc.method, "/api/v1/"+id, strings.NewReader(tc.body))
					req.Header.Set("Content-Type", tc.media)
					api.ServeHTTP(w, req)
					require.Equal(t, 400, w.Code)
					require.Contains(t, w.Body.String(), "编号")
					var invalid *validation.Errors
					require.ErrorAs(t, observed, &invalid)
					issues := invalid.Issues()
					require.Len(t, issues, 2)
					require.Equal(t, validation.Path{"id"}, issues[0].Path)
					require.Equal(t, validation.Path{"name"}, issues[1].Path)
				})
			}
		})
	}
}

func TestPathIssuesDoNotHideHardFailures(t *testing.T) {
	type edit struct {
		router.Meta `method:"PUT" path:"/{id}"`
		ID          int `path:"id"`
		Body        struct {
			Name string `json:"name"`
		}
	}
	g := endpoint.NewGroup("/api").Binding(binding.Options{Limits: request.Options{MaxBytes: 16}})
	api := buildAPI(t, g, func(context.Context, *edit) error {
		t.Fatal("invalid input reached business handler")
		return nil
	}, nil)
	for _, tc := range []struct {
		media, body string
		status      int
	}{
		{"text/plain", "{}", 415},
		{"application/json", `{"name":"too long"}`, 413},
		{"application/json", "{}", 400},
	} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/api/v1/bad", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", tc.media)
		api.ServeHTTP(w, req)
		require.Equal(t, tc.status, w.Code)
	}
}
