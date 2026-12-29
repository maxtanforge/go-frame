package modelreuse

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/maxtanforge/go-frame/http/openapi"
	"github.com/maxtanforge/go-frame/pagination"
	"github.com/stretchr/testify/require"
)

func TestDirectoryRoutes(t *testing.T) {
	var calls int
	search := func(_ context.Context, f Filter, w pagination.Window) (pagination.Page[Member], error) {
		calls++
		require.Equal(t, Filter{Team: "go", Active: false}, f)
		require.EqualValues(t, 2, w.Offset())
		return pagination.NewPage([]Member{{ID: "1", Name: "A", TeamName: "go", Email: "private"}}, w, 4)
	}
	load := func(_ context.Context, ids []string) ([]Member, error) {
		calls++
		if ids[0] == "blocked" {
			return nil, fmt.Errorf("private: %w", ErrUnavailable)
		}
		return []Member{{ID: "1", Name: "A", TeamName: "go"}, {ID: "2", Name: "B", TeamName: "go"}}, nil
	}
	api, err := NewDirectory(search, load)
	require.NoError(t, err)
	send := func(method, path, body string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, "/members"+path, strings.NewReader(body))
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		require.Equal(t, want, w.Code, w.Body.String())
		require.NotContains(t, w.Body.String(), "private")
		return w.Body.String()
	}
	for _, path := range []string{"/list", "/choices"} {
		text := send("GET", path+"?current=2&size=2&team=go&active=false", "", 200)
		require.Contains(t, text, `"pages":2`)
		require.Contains(t, text, `"total":4`)
		require.Equal(t, path == "/list", strings.Contains(text, `"team":"go"`))
	}
	send("GET", "/list?size=201", "", 400)
	require.Contains(t, send("POST", "/group", `{"ids":["1","1"]}`, 400), "成员编号不能重复")
	send("POST", "/group", `{"ids":["1"],"label":""}`, 400)
	require.Contains(t, send("POST", "/group", `{"ids":["1"],"label":"😀😀😀"}`, 400), "分组标签最多4个码元")
	send("POST", "/group", `{"ids":["123456789"]}`, 400)
	require.Equal(t, 2, calls)
	require.Contains(t, send("POST", "/group", `{"ids":["blocked"]}`, 400), ErrUnavailable.Message())
	text := send("POST", "/group", `{"ids":["2","1"],"label":"😀😀"}`, 200)
	var body struct {
		Data []TeamGroup `json:"data"`
	}
	require.NoError(t, json.Unmarshal([]byte(text), &body))
	require.Len(t, body.Data, 1)
	require.Equal(t, []Choice{{"2", "B"}, {"1", "A"}}, body.Data[0].Members)
	doc, err := openapi.Generate(api, openapi.Options{Title: "Directory", Version: "1", OperationIDs: []string{"member.group"}})
	require.NoError(t, err)
	require.Contains(t, string(doc), `"uniqueItems":true`)
	require.NotContains(t, string(doc), `"maxLength":4`)
	require.NotContains(t, string(doc), `"maxLength":8`)
	require.NotContains(t, string(doc), `"required":["ids","label"]`)
}

func TestGroupingRestoresRequestOrderAndRejectsMissingRecords(t *testing.T) {
	rows := []Member{{ID: "1", TeamName: "B"}, {ID: "2", TeamName: "A"}, {ID: "3", TeamName: "A"}}
	load := Lookup(func(context.Context, []string) ([]Member, error) { return rows, nil })
	groups, err := load.groups(t.Context(), &groupRequest{IDs: []string{"3", "1", "2"}})
	require.NoError(t, err)
	require.Len(t, groups, 2)
	require.Equal(t, "A", groups[0].Team)
	require.Equal(t, []Choice{{ID: "3"}, {ID: "2"}}, groups[0].Members)
	groups, err = load.groups(t.Context(), &groupRequest{IDs: []string{"3", "missing"}})
	require.ErrorIs(t, err, ErrUnavailable)
	require.Nil(t, groups)
	require.Equal(t, Filter{Active: true}, Filters{}.filter())
}

func TestGroupingIsolatesLookupArgumentsAndStopsOnCancellation(t *testing.T) {
	req := &groupRequest{IDs: []string{"2", "1"}}
	load := Lookup(func(_ context.Context, ids []string) ([]Member, error) {
		ids[0], ids[1] = ids[1], ids[0]
		return []Member{{ID: "1"}, {ID: "2"}}, nil
	})
	groups, err := load.groups(t.Context(), req)
	require.NoError(t, err)
	require.Equal(t, []string{"2", "1"}, req.IDs)
	require.Equal(t, []Choice{{ID: "2"}, {ID: "1"}}, groups[0].Members)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls := 0
	interrupted := Lookup(func(context.Context, []string) ([]Member, error) {
		calls++
		cancel()
		return nil, nil
	})
	for range 2 {
		groups, err = interrupted.groups(ctx, req)
		require.ErrorIs(t, err, context.Canceled)
		require.Nil(t, groups)
	}
	require.Equal(t, 1, calls)
}
