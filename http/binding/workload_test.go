package binding_test

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/maxtanforge/go-frame/http/binding"
	"github.com/maxtanforge/go-frame/validation/tags"
	"github.com/stretchr/testify/require"
)

func TestValidationWorkloadStatus(t *testing.T) {
	type query struct {
		N int    `query:"n" v:"gte=1,lte=5"`
		S string `query:"s" v:"required"`
	}
	h, err := binding.Query(func(context.Context, *query) (*int, error) { t.Fatal("handler reached"); return nil, nil }, binding.Options{Validation: tags.Options{MaxWork: 1}})
	require.NoError(t, err)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/?n=2&s=x", nil))
	require.Equal(t, 400, w.Code)
}
