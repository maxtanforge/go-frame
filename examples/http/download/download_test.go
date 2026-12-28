package download

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/stretchr/testify/require"
)

func TestExistingFile(t *testing.T) {
	const csv = "id,count\n42,7\n"
	download := respond.Adapter(func(w http.ResponseWriter, r *http.Request) (any, error) {
		file := respond.File{Name: "stock.csv", ContentType: "text/csv", Body: io.NopCloser(strings.NewReader(csv))}
		return nil, respond.WriteFile(w, r, file)
	})
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		rec := httptest.NewRecorder()
		download.ServeHTTP(rec, httptest.NewRequest(method, "/stock.csv", nil))
		require.Equal(t, http.StatusOK, rec.Code)
		require.Contains(t, rec.Header().Get("Content-Disposition"), "stock.csv")
		if method == http.MethodHead {
			require.Empty(t, rec.Body.String())
		} else {
			require.Equal(t, csv, rec.Body.String())
		}
	}
}

func TestExport(t *testing.T) {
	walk := Walk(func(_ context.Context, yield func(int64, int64) error) error { return yield(42, 7) })
	g := endpoint.NewGroup("/stock")
	require.NoError(t, g.Bind(walk.Export))
	group, err := g.Build()
	require.NoError(t, err)
	api, err := router.NewDeclared(nil, router.DeclaredOptions{Groups: []router.Group{group}})
	require.NoError(t, err)
	w := httptest.NewRecorder()
	api.ServeHTTP(w, httptest.NewRequest("GET", "/stock/v1/export", nil))
	require.Equal(t, 200, w.Code)
	require.Contains(t, w.Header().Get("Content-Disposition"), "stock.csv")
	require.Equal(t, "id,count\n42,7\n", w.Body.String())
}
