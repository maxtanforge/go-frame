package router_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/maxtanforge/go-frame/http/binding"
	"github.com/maxtanforge/go-frame/http/httperror"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/stretchr/testify/require"
)

func TestErrorPolicy(t *testing.T) {
	cause := errors.New("internal")
	var mapped int
	var events []respond.ErrorEvent
	r := router.New(quietLogger(), router.Options{Errors: &respond.ErrorPolicy{
		MapError: func(err error) error {
			mapped++
			return &httperror.Error{Status: 409, Code: 1001, Message: "conflict", Err: err}
		},
		OnError: func(_ context.Context, e respond.ErrorEvent) { events = append(events, e); panic("isolated") },
	}})
	r.Get("/reject", func(w http.ResponseWriter, r *http.Request) {
		respond.WriteError(w, r, cause)
		respond.WriteError(w, r, cause)
	})
	r.Get("/fail", respond.Adapter(func(http.ResponseWriter, *http.Request) (any, error) { return nil, cause }))
	r.Get("/panic", respond.Adapter(func(http.ResponseWriter, *http.Request) (any, error) { panic("failed") }))
	r.Get("/raw", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(403) })
	type input struct {
		N int `query:"n" v:"gte=1"`
	}
	legacy, e := binding.Query(func(context.Context, *input) (*int, error) { return nil, cause }, binding.Options{MapError: func(error) error { return nil }})
	require.NoError(t, e)
	r.Method("GET", "/legacy", legacy)
	for _, tc := range []struct {
		url          string
		status, code int
	}{{"/reject", 409, 1001}, {"/fail", 409, 1001}, {"/panic", 500, 500}, {"/raw", 403, 403}, {"/legacy?n=1", 500, 500}, {"/legacy?n=0", 400, 400}} {
		events = nil
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", tc.url, nil))
		require.Equal(t, tc.status, w.Code, tc.url)
		require.Len(t, events, 1)
		require.Equal(t, tc.status, events[0].Status)
		require.Equal(t, tc.code, events[0].Code)
		require.LessOrEqual(t, strings.Count(w.Body.String(), `"traceId"`), 1)
		require.NotContains(t, w.Body.String(), "internal")
	}
	require.Equal(t, 2, mapped)
}
