package reports

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/openapi"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/optional"
	"github.com/stretchr/testify/require"
)

type reportStatus int

func (reportStatus) EnumValues() []reportStatus { return []reportStatus{0, 1} }

// Legacy clients use names for the query parameter and numbers in the body.
func (s *reportStatus) UnmarshalText(b []byte) error {
	switch string(b) {
	case "draft":
		*s = 0
	case "published":
		*s = 1
	case "removed":
		*s = 2
	default:
		return errors.New("private parser diagnostics")
	}
	return nil
}

type statusQuery struct {
	router.Meta `method:"GET" path:"/status" operationId:"status.list"`
	Status      *reportStatus `query:"status" input:"trim,empty=omit,text" v:"enum"`
}

type statusPatch struct {
	router.Meta `method:"PATCH" path:"/status" operationId:"status.patch"`
	Status      optional.Field[reportStatus] `json:"status" v:"enum"`
}

func TestTypedStatus(t *testing.T) {
	g := endpoint.NewGroup("/reports")
	require.NoError(t, g.Bind(func(_ context.Context, q *statusQuery) (int, error) {
		if q.Status == nil {
			return -1, nil
		}
		return int(*q.Status), nil
	}))
	require.NoError(t, g.Bind(func(_ context.Context, q *statusPatch) (int, error) {
		return int(q.Status.ValueOr(1)), nil
	}))
	group, err := g.Build()
	require.NoError(t, err)
	api, err := router.NewDeclared(nil, router.DeclaredOptions{Groups: []router.Group{group}})
	require.NoError(t, err)
	for _, tc := range []struct {
		query  string
		code   int
		result string
	}{
		{"draft", 200, `"data":0`}, {"%20published+", 200, `"data":1`}, {"", 200, `"data":-1`}, {"removed", 400, ""}, {"bad", 400, ""}, {"draft&status=bad", 400, ""},
	} {
		w := httptest.NewRecorder()
		api.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/reports/v1/status?status="+tc.query, nil))
		require.Equal(t, tc.code, w.Code, w.Body.String())
		require.Contains(t, w.Body.String(), tc.result)
		require.NotContains(t, w.Body.String(), "private parser")
	}
	for _, publish := range []bool{false, true} {
		spec, err := openapi.Generate(api, openapi.Options{Title: "reports", Version: "v1", OperationIDs: []string{"status.list", "status.patch"}, IncludeEnums: publish})
		require.NoError(t, err)
		var doc map[string]any
		require.NoError(t, json.Unmarshal(spec, &doc))
		compact, err := json.Marshal(doc)
		require.NoError(t, err)
		want := 0
		if publish {
			want = 1
		}
		diff, err := openapi.Compare(spec, spec)
		require.NoError(t, err)
		require.Empty(t, diff)
		require.Equal(t, want, strings.Count(string(compact), `"enum":[0,1]`))
	}
}
