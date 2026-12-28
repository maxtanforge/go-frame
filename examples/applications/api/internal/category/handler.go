// Package category adapts the category feature to Frame's HTTP boundary.
package category

import (
	"context"
	"errors"

	"github.com/maxtanforge/go-frame/auth/principal"
	"github.com/maxtanforge/go-frame/examples/applications/api/internal/category/domain"
	"github.com/maxtanforge/go-frame/examples/applications/api/internal/category/model"
	"github.com/maxtanforge/go-frame/pagination"
	operationhttp "github.com/maxtanforge/go-frame/telemetry/operation/http"
)

// Handler maps validated transport inputs to business use cases.
type Handler struct {
	service domain.Service
	catalog *domain.Catalog
	create  CreateUseCase
}

func actor(ctx context.Context) string {
	p, ok := principal.FromContext(ctx)
	if !ok {
		return ""
	}
	return p.ID
}

func (h Handler) Detail(ctx context.Context, path *model.DetailReq) (*model.CategoryVO, error) {
	id, err := domain.ParseID(path.ID)
	if err != nil {
		return nil, httpError(err)
	}
	result, err := h.service.Find(ctx, actor(ctx), id)
	if err != nil {
		return nil, httpError(err)
	}
	return public(result), nil
}

func (h Handler) Patch(ctx context.Context, path *model.PatchReq) (*model.CategoryVO, error) {
	id, err := domain.ParseID(path.ID)
	if err != nil {
		return nil, httpError(err)
	}
	name, note := path.Body.Name, path.Body.Note
	result, err := h.service.Patch(ctx, actor(ctx), domain.PatchCommand{
		ID:   id,
		Name: domain.NameChange{Set: name.Present, Value: name.Value},
		Note: domain.NoteChange{Set: note.Present && !note.Null, Clear: note.Present && note.Null, Value: note.Value},
	})
	if err != nil {
		return nil, httpError(err)
	}
	return public(result), nil
}

func (h Handler) List(ctx context.Context, q *model.ListReq) (*pagination.Page[*model.CategoryVO], error) {
	id, err := domain.ParseID(q.ParentID)
	if err != nil {
		return nil, httpError(err)
	}
	window, err := q.Window()
	if err != nil {
		return nil, err
	}
	result, err := h.catalog.List(ctx, actor(ctx), domain.ListQuery{ParentID: id, Offset: window.Offset(), Size: window.Size()})
	if err != nil {
		return nil, httpError(err)
	}
	records := make([]*model.CategoryVO, len(result.Records))
	for i, m := range result.Records {
		records[i] = public(m)
	}
	page, err := pagination.NewPage(records, window, result.Total)
	return &page, err
}

func (h Handler) Delete(ctx context.Context, path *model.DeleteReq) (*model.DeleteVO, error) {
	id, err := domain.ParseID(path.ID)
	if err != nil {
		return nil, httpError(err)
	}
	if err := h.catalog.Delete(ctx, actor(ctx), id); err != nil {
		return nil, httpError(err)
	}
	return &model.DeleteVO{Deleted: true}, nil
}

type CreateUseCase func(context.Context, string, domain.ID, string) (domain.Entity, error)

func (h Handler) Create(ctx context.Context, in *model.CreateReq) (*model.CategoryVO, error) {
	parent, err := domain.ParseID(in.ParentID)
	if err != nil {
		return nil, httpError(err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	created, err := h.create(ctx, actor(ctx), parent, in.Body.Name)
	if canceled := ctx.Err(); canceled != nil {
		return nil, errors.Join(err, canceled)
	}
	if err != nil {
		return nil, httpError(err)
	}
	if !created.ID.Valid() {
		return nil, errors.New("category create returned invalid ID")
	}
	if err := operationhttp.SetResource(ctx, "category", created.ID.String()); err != nil {
		return nil, err
	}
	return public(created), nil
}

func public(m domain.Entity) *model.CategoryVO {
	out := &model.CategoryVO{ID: m.ID.String(), Name: m.Name}
	if m.HasNote {
		note := m.Note
		out.Note = &note
	}
	return out
}
