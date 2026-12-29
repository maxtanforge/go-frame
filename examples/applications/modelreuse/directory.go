package modelreuse

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/maxtanforge/go-frame/bizerror"
	"github.com/maxtanforge/go-frame/collection"
	"github.com/maxtanforge/go-frame/convert"
	"github.com/maxtanforge/go-frame/http/binding"
	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/httperror"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/pagination"
	"github.com/maxtanforge/go-frame/ptr"
	"github.com/maxtanforge/go-frame/validation/tags"
)

// ErrUnavailable intentionally does not distinguish missing and invisible IDs.
var ErrUnavailable = bizerror.New("member_unavailable", "成员不可用")

// Filter is shared by the table and the selection dialog.
type Filter struct {
	Team   string
	Active bool
}

// Filters holds the HTTP representation. Active defaults to true only if absent.
type Filters struct {
	Team   *string `query:"team" input:"trim" v:"ifpresent,min=1,utf16max=32"`
	Active *bool   `query:"active"`
}

func (f Filters) filter() Filter {
	return Filter{Team: ptr.Value(f.Team), Active: ptr.ValueOr(f.Active, true)}
}

type listRequest struct {
	router.Meta `method:"GET" path:"/list" operationId:"member.list"`
	pagination.Input
	Filters
}

type choicesRequest struct {
	router.Meta `method:"GET" path:"/choices" operationId:"member.choices"`
	pagination.Input
	Filters
}

// Choice is the smaller representation used in a selector.
type Choice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func choice(m Member) Choice { return Choice{ID: m.ID, Name: m.Name} }

type groupRequest struct {
	router.Meta `method:"POST" path:"/group" operationId:"member.group"`
	IDs         []string `json:"ids" label:"成员编号" v:"required,min=1,max=200,unique,dive,required,bytesmax=8"`
	Label       string   `json:"label" label:"分组标签" v:"ifpresent,required,utf16max=4"`
}

// TeamGroup uses request order, independent of database return order.
type TeamGroup struct {
	Team    string   `json:"team"`
	Label   string   `json:"label,omitempty"`
	Members []Choice `json:"members"`
}

// Search applies authorization, the chosen filter and the supplied window.
type Search func(context.Context, Filter, pagination.Window) (pagination.Page[Member], error)

// Lookup reads authorized records in one batch.
type Lookup func(context.Context, []string) ([]Member, error)

// NewDirectory registers two paginated read models and one batched lookup.
func NewDirectory(search Search, lookup Lookup) (*router.Declared, error) {
	if search == nil || lookup == nil {
		return nil, errors.New("directory: search and lookup required")
	}
	mapper, err := httperror.NewBusinessMapper(http.StatusBadRequest, ErrUnavailable)
	if err != nil {
		return nil, err
	}
	summary, err := convert.Prepare[Summary, Member]()
	if err != nil {
		return nil, err
	}
	options := binding.Options{Validation: tags.Options{Messages: map[string]string{
		"*.utf16max": "{label}最多{param}个码元",
		"IDs.unique": "成员编号不能重复",
	}}}
	g := endpoint.NewGroup("/members").WithoutVersion().Binding(options).RejectUnknown().Pagination(pagination.Policy{
		DefaultSize: 20, Limits: pagination.Limits{MaxSize: 200, MaxOffset: 10000},
	})
	list := func(ctx context.Context, q *listRequest) (*pagination.Page[Summary], error) {
		return endpoint.Page(ctx, q.Input, q.filter(), search, summary)
	}
	choices := func(ctx context.Context, q *choicesRequest) (*pagination.Page[Choice], error) {
		return endpoint.PageValues(ctx, q.Input, q.filter(), search, choice)
	}
	if err := g.BindMethods(list, choices, lookup.groups); err != nil {
		return nil, err
	}
	group, err := g.Build()
	if err != nil {
		return nil, err
	}
	return router.NewDeclared(nil, router.DeclaredOptions{Groups: []router.Group{group}, Router: router.Options{Errors: &respond.ErrorPolicy{MapError: mapper.MapError}}})
}

func (load Lookup) groups(ctx context.Context, q *groupRequest) ([]TeamGroup, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// The storage adapter may sort its IN arguments in place.
	rows, err := load(ctx, slices.Clone(q.IDs))
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	byID, err := collection.IndexBy(rows, func(m Member) string { return m.ID })
	if err != nil {
		return nil, err
	}
	ordered := make([]Member, len(q.IDs))
	for i, id := range q.IDs {
		m, ok := byID[id]
		if !ok {
			return nil, ErrUnavailable
		}
		ordered[i] = m
	}
	team := func(m Member) string { return m.TeamName }
	grouped := collection.GroupBy(ordered, team)
	teams := collection.Distinct(collection.Map(ordered, team))
	return collection.Map(teams, func(name string) TeamGroup {
		return TeamGroup{Team: name, Label: q.Label, Members: collection.Map(grouped[name], choice)}
	}), nil
}
