package modelreuse

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/stretchr/testify/require"
)

func TestInputUsesOnlyEditableFields(t *testing.T) {
	var changes []Change
	group := endpoint.NewGroup("/api").WithoutVersion().RejectUnknown()
	require.NoError(t, group.BindMethods(
		func(_ context.Context, in *CreateRequest) (string, error) {
			changes = append(changes, in.Change())
			return "created", nil
		},
		func(_ context.Context, in *ReplaceRequest) (string, error) {
			changes = append(changes, in.Body.Change())
			return in.ID, nil
		},
	))
	routes, err := group.Build()
	require.NoError(t, err)
	api, err := router.NewDeclared(nil, router.DeclaredOptions{Groups: []router.Group{routes}})
	require.NoError(t, err)
	for _, tc := range []struct {
		method, path string
	}{{"POST", "/api/members"}, {"PUT", "/api/members/9"}} {
		send := func(body string) *httptest.ResponseRecorder {
			r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(body))
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			api.ServeHTTP(w, r)
			return w
		}
		w := send(`{"name":"Ada","team":"Tools"}`)
		require.Equal(t, 200, w.Code, w.Body.String())
		if tc.method == "PUT" {
			require.Contains(t, w.Body.String(), `"data":"9"`)
		}
		require.Equal(t, 400, send(`{"name":"Ada"}`).Code)
		require.Equal(t, 400, send(`{"name":"Ada","team":"Tools","owner":"admin"}`).Code)
	}
	expected := Change{Name: "Ada", Team: "Tools"}
	require.Equal(t, []Change{expected, expected}, changes)
}

func TestDirectoryAndAuthorizedDetail(t *testing.T) {
	member := Member{ID: "7", Name: "Ada", TeamName: "Tools", Email: "private@example.org", Owner: "internal"}
	list, err := Directory([]Member{member})
	require.NoError(t, err)
	data, err := json.Marshal(list)
	require.NoError(t, err)
	require.JSONEq(t, `[{"id":"7","name":"Ada","team":"Tools"}]`, string(data))
	detail, err := NewDetail(member)
	require.NoError(t, err)
	require.Equal(t, list[0], detail.Summary)
	data, err = json.Marshal(detail)
	require.NoError(t, err)
	require.JSONEq(t, `{"id":"7","name":"Ada","team":"Tools","email":"private@example.org"}`, string(data))
}
