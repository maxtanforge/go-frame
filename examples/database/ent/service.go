package main

import (
	"context"
	"database/sql"
	entsql "entgo.io/ent/dialect/sql"
	"errors"

	entdb "github.com/maxtanforge/go-frame/database/ent"
	"github.com/maxtanforge/go-frame/examples/database/ent/ent"
	"github.com/maxtanforge/go-frame/examples/database/ent/ent/product"
	"github.com/maxtanforge/go-frame/examples/database/ent/ent/productevent"
	"github.com/maxtanforge/go-frame/pagination"
)

var ErrNotFound = errors.New("product not found")
var ErrInvalid = errors.New("invalid product input")

type Service struct {
	DB     *ent.Client
	sorter *entdb.Sorter[product.OrderOption]
}

func NewService(db *ent.Client) (Service, error) {
	if db == nil {
		return Service{}, errors.New("product service: client is required")
	}
	sorter, err := entdb.NewSorter(map[string]entdb.SortOptions[product.OrderOption]{
		"id":    {Asc: product.ByID(entsql.OrderAsc()), Desc: product.ByID(entsql.OrderDesc())},
		"name":  {Asc: product.ByName(entsql.OrderAsc()), Desc: product.ByName(entsql.OrderDesc())},
		"price": {Asc: product.ByPrice(entsql.OrderAsc()), Desc: product.ByPrice(entsql.OrderDesc())},
	}, []pagination.Sort{{Field: "id"}})
	if err != nil {
		return Service{}, err
	}
	return Service{DB: db, sorter: sorter}, nil
}

var productErrors = entdb.ErrorClassifier{
	IsNotFound: ent.IsNotFound, IsConstraint: ent.IsConstraintError, IsValidation: ent.IsValidationError,
}

const systemActor = "ent-example"

func (s Service) Create(ctx context.Context, in CreateProduct) (*ent.Product, error) {
	if err := validateCreate(in); err != nil {
		return nil, err
	}
	var p *ent.Product
	err := entdb.WithTx(ctx, s.DB.Tx, func(tx *ent.Tx) error {
		var err error
		p, err = tx.Product.Create().SetName(in.Name).SetPrice(in.Price).SetActive(in.Active).SetNillableNote(in.Note).Save(ctx)
		if err != nil {
			return err
		}
		return writeEvent(ctx, tx.Client(), p.ID, productevent.ActionCreated)
	})
	if err != nil {
		return nil, err
	}
	return p.Unwrap(), nil
}
func (s Service) Patch(ctx context.Context, id int64, in PatchProduct) (*ent.Product, error) {
	if id <= 0 {
		return nil, ErrInvalid
	}
	if err := validatePatch(in); err != nil {
		return nil, err
	}
	var p *ent.Product
	err := entdb.WithTx(ctx, s.DB.Tx, func(tx *ent.Tx) error {
		// Lock before changing fields; event writes and the update share this transaction.
		if _, err := tx.Product.Query().Where(product.IDEQ(id)).ForUpdate().Only(ctx); err != nil {
			return mapNotFound(err)
		}
		update := tx.Product.UpdateOneID(id).
			SetNillableName(in.Name.ValuePtr()).
			SetNillablePrice(in.Price.ValuePtr()).
			SetNillableActive(in.Active.ValuePtr())
		if err := entdb.ApplyField(in.Note, update.SetNote, update.ClearNote); err != nil {
			return err
		}
		var err error
		p, err = update.Save(ctx)
		if err != nil {
			return mapNotFound(err)
		}
		return writeEvent(ctx, tx.Client(), id, productevent.ActionUpdated)
	})
	if err != nil {
		return nil, err
	}
	return p.Unwrap(), nil
}
func (s Service) Find(ctx context.Context, id int64) (*ent.Product, error) {
	if id <= 0 {
		return nil, ErrInvalid
	}
	p, err := s.DB.Product.Get(ctx, id)
	return p, mapNotFound(err)
}
func (s Service) Delete(ctx context.Context, id int64) error {
	if id <= 0 {
		return ErrInvalid
	}
	return entdb.WithTx(ctx, s.DB.Tx, func(tx *ent.Tx) error {
		if err := tx.Product.DeleteOneID(id).Exec(ctx); err != nil {
			return mapNotFound(err)
		}
		return writeEvent(ctx, tx.Client(), id, productevent.ActionDeleted)
	})
}

// filteredProducts is shared by counted pages and scrolling exports.
func filteredProducts(client *ent.Client, in ListProducts) (*ent.ProductQuery, error) {
	search, err := entdb.Keyword(in.Keyword, product.Or, product.NameContains, product.NoteContains)
	if err != nil {
		return nil, err
	}
	period, err := entdb.TimeRange(in.Start, in.End, product.CreatedAtGTE, product.CreatedAtLT)
	if errors.Is(err, entdb.ErrTimeRange) {
		return nil, ErrInvalid
	}
	if err != nil {
		return nil, err
	}
	filters := entdb.NewFilters(search...)
	filters.AddIf(len(period) > 0, period...)
	entdb.AddValue(filters, in.Active, product.ActiveEQ)
	predicates, err := filters.Values()
	if err != nil {
		return nil, err
	}
	return client.Product.Query().Where(predicates...), nil
}

func (s Service) List(ctx context.Context, in ListProducts) (pagination.Page[*ent.Product], error) {
	w, err := in.Window()
	if err != nil {
		return pagination.Page[*ent.Product]{}, ErrInvalid
	}
	sort := in.Sort
	if sort == "" {
		sort = "id"
	}
	order, err := s.sorter.Resolve([]pagination.Sort{{Field: sort, Desc: in.Desc}})
	if errors.Is(err, pagination.ErrInvalid) {
		return pagination.Page[*ent.Product]{}, ErrInvalid
	}
	if err != nil {
		return pagination.Page[*ent.Product]{}, err
	}
	var page pagination.Page[*ent.Product]
	begin := func(ctx context.Context) (*ent.Tx, error) {
		return s.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	}
	err = entdb.WithTx(ctx, begin, func(tx *ent.Tx) error {
		query, queryErr := filteredProducts(tx.Client(), in)
		if queryErr != nil {
			return queryErr
		}
		query.Order(order...)
		page, queryErr = entdb.QueryPage(ctx, query, w)
		return queryErr
	})
	if err != nil {
		return pagination.Page[*ent.Product]{}, err
	}
	for _, record := range page.Records {
		record.Unwrap()
	}
	return page, nil
}
func writeEvent(ctx context.Context, client *ent.Client, id int64, action productevent.Action) error {
	return client.ProductEvent.Create().SetProductID(id).SetAction(action).Exec(ctx)
}
func mapNotFound(err error) error {
	if productErrors.Classify(err) == entdb.ErrorNotFound {
		return errors.Join(ErrNotFound, err)
	}
	return err
}

// Scroll returns one window without a count query: one extra row proves whether
// a following page exists. Large tables where COUNT dominates latency use this
// instead of List; a unique stable order (id by default) is required either way.
func (s Service) Scroll(ctx context.Context, in ListProducts) (pagination.Slice[*ent.Product], error) {
	w, err := in.Window()
	if err != nil {
		return pagination.Slice[*ent.Product]{}, ErrInvalid
	}
	sort := in.Sort
	if sort == "" {
		sort = "id"
	}
	order, err := s.sorter.Resolve([]pagination.Sort{{Field: sort, Desc: in.Desc}})
	if errors.Is(err, pagination.ErrInvalid) {
		return pagination.Slice[*ent.Product]{}, ErrInvalid
	}
	if err != nil {
		return pagination.Slice[*ent.Product]{}, err
	}
	query, err := filteredProducts(s.DB, in)
	if err != nil {
		return pagination.Slice[*ent.Product]{}, err
	}
	query.Order(order...)
	rows, err := entdb.QuerySlice(ctx, query, w)
	if err != nil {
		return pagination.Slice[*ent.Product]{}, err
	}
	// Scroll reads outside a transaction: the entities carry the pool driver
	// already, so they need no Unwrap.
	return rows, nil
}
