package reports

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/maxtanforge/go-frame/http/binding"
	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/request"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/validation"
	"github.com/maxtanforge/go-frame/validation/tags"
	"github.com/stretchr/testify/require"
)

func TestReportHistory(t *testing.T) {
	g := endpoint.NewGroup("/reports")
	require.NoError(t, g.Bind(func(_ context.Context, q *HistoryReq) (string, error) {
		return q.Since.Format(time.DateOnly), nil
	}))
	group, err := g.Build()
	require.NoError(t, err)
	api, err := router.NewDeclared(nil, router.DeclaredOptions{Groups: []router.Group{group}})
	require.NoError(t, err)
	for _, tc := range []struct {
		path   string
		status int
		want   string
	}{
		{"1/history", 200, "2026-01-01"},
		{"1/history?ts=123", 200, "2026-01-01"},
		{"1/history?since=2026-02-01", 200, "2026-02-01"},
		{"0/history?since=bad", 400, "报表编号"},
	} {
		w := httptest.NewRecorder()
		api.ServeHTTP(w, httptest.NewRequest("GET", "/reports/v1/"+tc.path, nil))
		require.Equal(t, tc.status, w.Code)
		require.Contains(t, w.Body.String(), tc.want)
	}
}

func TestStrictReportFilters(t *testing.T) {
	g := endpoint.NewGroup("/reports")
	require.NoError(t, g.With().RejectUnknown().Bind(func(_ context.Context, q *HistoryReq) (string, error) {
		return q.Since.Format(time.DateOnly), nil
	}))
	group, err := g.Build()
	require.NoError(t, err)
	api, err := router.NewDeclared(nil, router.DeclaredOptions{Groups: []router.Group{group}})
	require.NoError(t, err)
	for query, want := range map[string]int{"?since=2026-02-01": 200, "?sine=2026-02-01": 400} {
		w := httptest.NewRecorder()
		api.ServeHTTP(w, httptest.NewRequest("GET", "/reports/v1/1/history"+query, nil))
		require.Equal(t, want, w.Code)
	}
}

func TestReportInputs(t *testing.T) {
	// The worker validates the persisted filters before querying. The service
	// still rechecks data access for the actor at execution time.
	rules, err := tags.Prepare(reflect.TypeFor[MonthQuery](), tags.Options{})
	require.NoError(t, err)
	base := request.Options{MaxBytes: 1024}
	page, err := binding.Query(func(_ context.Context, q *MonthQuery) (*int, error) { return q.Month, nil }, binding.Options{Limits: base})
	require.NoError(t, err)
	strict := request.Options{RejectUnknown: true}.WithDefaults(base)
	exportMessages := tags.Options{Messages: map[string]string{"Month.type": "导出月份格式错误"}}.WithDefaults(tags.Options{Language: "zh"})
	export, err := binding.Query(func(_ context.Context, q *MonthQuery) (*string, error) { v := strconv.Itoa(*q.Month); return &v, nil }, binding.Options{Limits: strict, Validation: exportMessages})
	require.NoError(t, err)
	for _, tc := range []struct {
		handler http.Handler
		status  int
	}{{page, 200}, {export, 400}} {
		w := httptest.NewRecorder()
		tc.handler.ServeHTTP(w, httptest.NewRequest("GET", "/?month=202612&extra=1", nil))
		require.Equal(t, tc.status, w.Code)
	}
	invalid := httptest.NewRecorder()
	export.ServeHTTP(invalid, httptest.NewRequest("GET", "/?month=bad", nil))
	require.Equal(t, 400, invalid.Code)
	require.Contains(t, invalid.Body.String(), "导出月份格式错误")
	for _, tc := range []struct{ month, message string }{{"", "统计月份必填"}, {"0", "统计月份格式错误"}, {"202613", "统计月份格式错误"}, {"202612", ""}} {
		q := MonthQuery{}
		query := ""
		if tc.month != "" {
			month, err := strconv.Atoi(tc.month)
			require.NoError(t, err)
			q.Month = &month
			query = "?month=" + tc.month
		}
		taskErr := rules.Validate(&q, nil)
		if tc.message == "" {
			require.NoError(t, taskErr)
		} else {
			var issues *validation.Errors
			require.ErrorAs(t, taskErr, &issues)
			require.Equal(t, tc.message, issues.FirstMessage())
		}
		for path, handler := range map[string]http.Handler{"/page": page, "/export": export} {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest("GET", path+query, nil))
			if tc.message == "" {
				require.Equal(t, 200, w.Code)
				require.Contains(t, w.Body.String(), tc.month)
			} else {
				require.Equal(t, 400, w.Code)
				require.Contains(t, w.Body.String(), tc.message)
			}
		}
	}
}

func TestEmbeddedInput(t *testing.T) {
	type Fields struct {
		Name string `json:"name" v:"required"`
	}
	type update struct {
		router.Meta `method:"POST" path:"/update"`
		Fields
		ID string `json:"id" v:"required"`
	}
	g := endpoint.NewGroup("/students")
	require.NoError(t, g.Bind(func(_ context.Context, in *update) (string, error) { return in.ID + in.Name, nil }))
	routes, err := g.Build()
	require.NoError(t, err)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/students/v1/update", strings.NewReader(`{"id":"01","name":"Alice"}`))
	req.Header.Set("Content-Type", "application/json")
	routes.Routes[0].Handler.ServeHTTP(w, req)
	require.Equal(t, 200, w.Code)
	require.Contains(t, w.Body.String(), "01Alice")
	type duplicate struct {
		router.Meta `method:"POST" path:"/update"`
		Fields
		Alias string `json:"name"`
	}
	require.Error(t, endpoint.NewGroup("/").Bind(func(context.Context, *duplicate) error { return nil }))
}

func TestReportPeriod(t *testing.T) {
	calls := 0
	group, err := PeriodRoute(func(_ context.Context, q *PeriodReq) (string, error) {
		calls++
		return q.Start.Format(time.DateOnly), nil
	})
	require.NoError(t, err)
	api, err := router.NewDeclared(nil, router.DeclaredOptions{Groups: []router.Group{group}})
	require.NoError(t, err)
	for _, tc := range []struct {
		body   string
		status int
		msg    string
	}{
		{`{"end":"2026-03-01"}`, 400, "请选择开始日期"},
		{`{"start":"2026-02-29","end":"2026-03-01"}`, 400, "开始日期格式应为 YYYY-MM-DD"},
		{`{"start":"2026-02-30","end":"2026-03-01"}`, 400, "开始日期格式应为 YYYY-MM-DD"},
		{`{"start":"2026/02/28","end":"2026-03-01"}`, 400, "开始日期格式应为 YYYY-MM-DD"},
		{`{"start":"2026-03-02","end":"2026-03-01"}`, 400, "结束日期不能早于开始日期"},
		{`{"start":"2024-02-29","end":"2024-02-29"}`, 200, "2024-02-29"},
		{`{"start":"2026-02-28","end":"2026-03-01"}`, 200, "2026-02-28"},
	} {
		r := httptest.NewRequest("POST", "/reports/v1/period", strings.NewReader(tc.body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		require.Equal(t, tc.status, w.Code, w.Body.String())
		require.Contains(t, w.Body.String(), tc.msg)
	}
	require.Equal(t, 2, calls)
}
