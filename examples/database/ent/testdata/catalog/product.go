package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	entdb "github.com/maxtanforge/go-frame/database/ent"
)

type Product struct{ ent.Schema }

func (Product) Mixin() []ent.Mixin { return []ent.Mixin{entdb.SoftDeleteMixin{}} }
func (Product) Fields() []ent.Field {
	return []ent.Field{
		field.String("name"),
		field.Int("status"),
		field.Bool("active"),
		field.Int64("amount").Optional().Nillable().StructTag(`json:"amount,string,omitempty"`),
		field.String("note").Optional().Nillable(),
		field.String("secret").Optional(),
	}
}
