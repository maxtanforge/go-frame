package entdb

import (
	"context"
	"errors"
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/sql"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/mixin"
	"github.com/maxtanforge/go-frame/internal/isnil"
)

const deletedAt = "deleted_at"

// SoftDeleteMixin declares the nullable deletion timestamp. Register the
// matching hook and traversal filter on each participating generated client.
type SoftDeleteMixin struct{ mixin.Schema }

// Fields adds deleted_at to a participating schema.
func (SoftDeleteMixin) Fields() []ent.Field {
	return []ent.Field{field.Time(deletedAt).Optional().Nillable()}
}

type includeDeletedKey struct{}
type purgeKey struct{}

// WithDeleted includes archived rows in reads. It never enables hard deletion.
func WithDeleted(ctx context.Context) context.Context {
	return context.WithValue(ctx, includeDeletedKey{}, true)
}

// WithPurge permits physical deletion of already archived rows only.
// Only call this after the application has authorized the maintenance operation.
func WithPurge(ctx context.Context) context.Context {
	return context.WithValue(ctx, purgeKey{}, true)
}

// FilterDeleted is called from the generated intercept.TraverseFunc, so
// edge traversal and root queries use the same visibility predicate.
func FilterDeleted(ctx context.Context, q interface{ WhereP(...func(*sql.Selector)) }) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if isnil.Check(q) {
		return ErrQuery
	}
	if ctx.Value(includeDeletedKey{}) != true {
		q.WhereP(sql.FieldIsNull(deletedAt))
	}
	return nil
}

type deleteMutation[C ent.Mutator] interface {
	ent.Mutation
	SetDeletedAt(time.Time)
	SetOp(ent.Op)
	WhereP(...func(*sql.Selector))
	Client() C
}

// NewSoftDeleteHook rewrites Delete and DeleteOne into guarded bulk updates.
// C is the generated *ent.Client. Redispatch via the mutation's own client so
// the transaction and update audit hooks participate in the same write.
func NewSoftDeleteHook[C ent.Mutator]() ent.Hook {
	return func(next ent.Mutator) ent.Mutator {
		return ent.MutateFunc(func(ctx context.Context, m ent.Mutation) (ent.Value, error) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if !m.Op().Is(ent.OpDelete | ent.OpDeleteOne) {
				return next.Mutate(ctx, m)
			}
			d, ok := m.(deleteMutation[C])
			if !ok {
				return nil, errors.New("entdb: soft delete requires a compatible mutation")
			}
			if ctx.Value(purgeKey{}) == true {
				d.WhereP(sql.FieldNotNull(deletedAt))
				return next.Mutate(ctx, m)
			}
			client := d.Client()
			if isnil.Check(client) {
				return nil, errors.New("entdb: missing soft delete client")
			}
			d.WhereP(sql.FieldIsNull(deletedAt))
			d.SetOp(ent.OpUpdate)
			d.SetDeletedAt(time.Now().UTC().Truncate(time.Millisecond))
			return client.Mutate(ctx, d)
		})
	}
}
