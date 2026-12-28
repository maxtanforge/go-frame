// Package store persists business category snapshots with native Ent queries.
package store

import (
	"context"
	"database/sql"
	"errors"

	entdb "github.com/maxtanforge/go-frame/database/ent"
	"github.com/maxtanforge/go-frame/examples/applications/api/internal/category/domain"
	generated "github.com/maxtanforge/go-frame/examples/applications/api/internal/ent"
	"github.com/maxtanforge/go-frame/examples/applications/api/internal/ent/book"
	entcategory "github.com/maxtanforge/go-frame/examples/applications/api/internal/ent/category"
)

// Store uses the caller's configured Ent driver and transaction boundaries.
type Store struct{ client *generated.Client }

var _ domain.CatalogRepository = (*Store)(nil)

// New requires a generated client configured with a SQL driver.
func New(client *generated.Client) (*Store, error) {
	if client == nil {
		return nil, errors.New("category store: Ent client required")
	}
	return &Store{client: client}, nil
}
func snapshot(v *generated.Category) domain.Entity {
	id, _ := domain.NewID(v.ID)
	parent, _ := domain.NewID(v.ParentID)
	m := domain.Entity{ID: id, ParentID: parent, Owner: v.Owner, Name: v.Name, System: v.System}
	if v.Note != nil {
		m.Note = *v.Note
		m.HasNote = true
	}
	return m
}
func translated(err error) error {
	if generated.IsNotFound(err) {
		return errors.Join(domain.ErrNotFound, err)
	}
	return err
}
func validateEntity(m domain.Entity) error {
	if !m.ID.Valid() || !m.ParentID.Valid() || m.Owner == "" || len(m.Owner) > 128 {
		return domain.ErrInvalid
	}
	if err := domain.ValidateName(m.Name); err != nil {
		return err
	}
	if m.HasNote {
		return domain.ValidateNote(m.Note)
	}
	return nil
}

// Find returns a value snapshot without sharing a mutable entity pointer.
func (s *Store) Find(ctx context.Context, id domain.ID) (domain.Entity, error) {
	if !id.Valid() {
		return domain.Entity{}, domain.ErrInvalid
	}
	v, err := s.client.Category.Get(ctx, id.Int64())
	if err != nil {
		return domain.Entity{}, translated(err)
	}
	return snapshot(v), nil
}

// Create locks the parent and authorizes before inserting a user category.
func (s *Store) Create(ctx context.Context, m domain.Entity, check func(string) error) (domain.Entity, error) {
	if check == nil || m.System {
		return domain.Entity{}, domain.ErrInvalid
	}
	if err := validateEntity(m); err != nil {
		return domain.Entity{}, err
	}
	return entdb.WithTxResult(ctx, s.client.Tx, func(tx *generated.Tx) (domain.Entity, error) {
		client := tx.Client()
		parent, err := client.Book.Query().Where(book.IDEQ(m.ParentID.Int64())).ForUpdate().Only(ctx)
		if err != nil {
			return domain.Entity{}, translated(err)
		}
		if err := check(parent.Owner); err != nil {
			return domain.Entity{}, err
		}
		if err := ctx.Err(); err != nil {
			return domain.Entity{}, err
		}
		if m.Owner != parent.Owner {
			return domain.Entity{}, domain.ErrForbidden
		}
		create := client.Category.Create().SetID(m.ID.Int64()).SetParentID(m.ParentID.Int64()).SetOwner(m.Owner).SetName(m.Name).SetSystem(false)
		if m.HasNote {
			create.SetNote(m.Note)
		}
		v, err := create.Save(ctx)
		if err != nil {
			return domain.Entity{}, translated(err)
		}
		return snapshot(v), nil
	})
}

// Update locks, runs the business callback, and persists only name and note.
func (s *Store) Update(ctx context.Context, id domain.ID, change func(*domain.Entity) error) (domain.Entity, error) {
	if !id.Valid() || change == nil {
		return domain.Entity{}, domain.ErrInvalid
	}
	return entdb.WithTxResult(ctx, s.client.Tx, func(tx *generated.Tx) (domain.Entity, error) {
		client := tx.Client()
		v, err := client.Category.Query().Where(entcategory.IDEQ(id.Int64())).ForUpdate().Only(ctx)
		if err != nil {
			return domain.Entity{}, translated(err)
		}
		before := snapshot(v)
		after := before
		if err := change(&after); err != nil {
			return domain.Entity{}, err
		}
		if err := ctx.Err(); err != nil {
			return domain.Entity{}, err
		}
		if before.ID != after.ID || before.ParentID != after.ParentID || before.Owner != after.Owner || before.System != after.System {
			return domain.Entity{}, domain.ErrImmutable
		}
		if err := validateEntity(after); err != nil {
			return domain.Entity{}, err
		}
		update := client.Category.UpdateOneID(id.Int64()).SetName(after.Name)
		if after.HasNote {
			update.SetNote(after.Note)
		} else {
			update.ClearNote()
		}
		saved, err := update.Save(ctx)
		if err != nil {
			return domain.Entity{}, translated(err)
		}
		return snapshot(saved), nil
	})
}

// Delete checks a locked snapshot before removing it.
func (s *Store) Delete(ctx context.Context, id domain.ID, check func(domain.Entity) error) error {
	if !id.Valid() || check == nil {
		return domain.ErrInvalid
	}
	return entdb.WithTx(ctx, s.client.Tx, func(tx *generated.Tx) error {
		client := tx.Client()
		v, err := client.Category.Query().Where(entcategory.IDEQ(id.Int64())).ForUpdate().Only(ctx)
		if err != nil {
			return translated(err)
		}
		if err := check(snapshot(v)); err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		return translated(client.Category.DeleteOneID(id.Int64()).Exec(ctx))
	})
}

// List authorizes the parent in a ReadCommitted transaction, then counts and
// reads in ascending ID order. Count and records can see different commits.
func (s *Store) List(ctx context.Context, parentID domain.ID, offset, size int64, check func(string) error) ([]domain.Entity, int64, error) {
	maxInt := int64(int(^uint(0) >> 1))
	if !parentID.Valid() || check == nil || offset < 0 || offset > maxInt || size < 1 || size > maxInt {
		return nil, 0, domain.ErrInvalid
	}
	result := make([]domain.Entity, 0)
	var total int
	begin := func(ctx context.Context) (*generated.Tx, error) {
		return s.client.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	}
	err := entdb.WithTx(ctx, begin, func(tx *generated.Tx) error {
		client := tx.Client()
		parent, err := client.Book.Get(ctx, parentID.Int64())
		if err != nil {
			return translated(err)
		}
		if err := check(parent.Owner); err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		q := client.Category.Query().Where(entcategory.ParentIDEQ(parentID.Int64()), entcategory.OwnerEQ(parent.Owner))
		total, err = q.Clone().Count(ctx)
		if err != nil {
			return err
		}
		rows, err := q.Order(generated.Asc(entcategory.FieldID)).Offset(int(offset)).Limit(int(size)).All(ctx)
		if err != nil {
			return err
		}
		for _, v := range rows {
			result = append(result, snapshot(v))
		}
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	return result, int64(total), nil
}
