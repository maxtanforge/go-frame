// Package model contains the transport contract for category operations.
package model

import (
	"github.com/maxtanforge/go-frame/examples/applications/api/internal/category/domain"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/optional"
	"github.com/maxtanforge/go-frame/pagination"
	"github.com/maxtanforge/go-frame/validation"
)

type DetailReq struct {
	router.Meta `method:"GET" path:"/categories/{id}" operationId:"category.detail"`
	ID          string `path:"id"`
}

type PatchReq struct {
	router.Meta `method:"PATCH" path:"/categories/{id}" operationId:"category.patch"`
	ID          string `path:"id"`
	Body        struct {
		Name optional.Field[string] `json:"name"`
		Note optional.Field[string] `json:"note" nullable:"true"`
	}
}

type DeleteReq struct {
	router.Meta `method:"DELETE" path:"/categories/{id}" operationId:"category.delete"`
	ID          string `path:"id"`
}

type CreateReq struct {
	router.Meta `method:"POST" path:"/books/{bookId}/categories" operationId:"category.create"`
	ParentID    string `path:"bookId" v:"present"`
	Body        struct {
		Name string `json:"name" v:"present"`
	}
}

type ListReq struct {
	router.Meta `method:"GET" path:"/books/{bookId}/categories" operationId:"category.list"`
	ParentID    string `path:"bookId" v:"present"`
	pagination.Input
}

func checkID(c *validation.Context, field, raw, resource string) {
	if c.Valid(field) {
		if _, err := domain.ParseID(raw); err != nil {
			c.Add(field, "canonical_id", resource+" ID must be a canonical positive integer")
		}
	}
}

func (r *DetailReq) Validate(c *validation.Context) { checkID(c, "ID", r.ID, "category") }

func (r *PatchReq) Validate(c *validation.Context) { checkID(c, "ID", r.ID, "category") }

func (r *DeleteReq) Validate(c *validation.Context) { checkID(c, "ID", r.ID, "category") }

func (r *ListReq) Validate(c *validation.Context) { checkID(c, "ParentID", r.ParentID, "book") }

func (r *CreateReq) Validate(c *validation.Context) { checkID(c, "ParentID", r.ParentID, "book") }
