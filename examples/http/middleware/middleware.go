// Package middleware demonstrates phase ordering and per-method policy.
package middleware

import (
	"context"
	"net/http"

	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/httperror"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/http/router"
)

// ListReq selects the read-only operation.
type ListReq struct {
	router.Meta `method:"GET" path:"/list" operationId:"item.list"`
}

// CreateReq requires a name after the maintenance check succeeds.
type CreateReq struct {
	router.Meta `method:"POST" path:"/create" operationId:"item.create"`
	Name        string `json:"name" v:"present"`
}

// Group applies trace before audit even though audit is registered first.
// Only creation is subject to the maintenance policy.
func Group(trace, audit func(http.Handler) http.Handler, readOnly func() bool) (router.Group, error) {
	g := endpoint.NewGroup("/items").Use(audit).UseAt(router.Matched, trace)
	if err := g.Bind(func(context.Context, *ListReq) ([]string, error) { return []string{}, nil }); err != nil {
		return router.Group{}, err
	}
	if err := g.With(writable(readOnly)).Bind(func(_ context.Context, in *CreateReq) (string, error) { return in.Name, nil }); err != nil {
		return router.Group{}, err
	}
	return g.Build()
}

func writable(readOnly func() bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if readOnly == nil || readOnly() {
				respond.WriteError(w, r, &httperror.Error{Status: http.StatusServiceUnavailable, Message: "maintenance"})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
