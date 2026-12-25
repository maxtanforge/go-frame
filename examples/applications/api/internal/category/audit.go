package category

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/maxtanforge/go-frame/examples/applications/api/internal/category/domain"
	"github.com/maxtanforge/go-frame/http/httperror"
	"github.com/maxtanforge/go-frame/http/respond"
	operationhttp "github.com/maxtanforge/go-frame/telemetry/operation/http"
)

// Record the parent after authentication and before reading the body.
// Failed decoding or creation must not overwrite the parent with a child.
func recordParent(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		if ctx.Err() != nil {
			return
		}
		parent, err := domain.ParseID(chi.URLParam(r, "bookId"))
		if err != nil {
			respond.WriteError(w, r, &httperror.Error{Status: http.StatusBadRequest, Message: "book ID must be a canonical positive integer", Err: err})
			return
		}
		if err := operationhttp.SetResource(ctx, "book", parent.String()); err != nil {
			respond.WriteError(w, r, err)
			return
		}
		next.ServeHTTP(w, r)
	})
}
