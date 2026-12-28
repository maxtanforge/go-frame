package domain

import "context"

// Repository defines only the capabilities this feature needs. Update must
// atomically load, invoke change, and write under a transaction/lock. Return an
// independent snapshot; never retain the callback pointer. Callback errors and
// observed context cancellation must discard all mutations. The callback must
// not escape its pointer. Find returns an independent snapshot too.
type Repository interface {
	Find(context.Context, ID) (Entity, error)
	Update(context.Context, ID, func(*Entity) error) (Entity, error)
}

// CatalogRepository owns atomic parent authorization and persistence. Create and
// List invoke check with the parent's owner within their transaction. List uses
// ascending category ID order; its numeric arguments are offset and size.
// Count and records may observe different committed snapshots at ReadCommitted.
// Delete invokes check with an independent snapshot before deleting. Callback
// errors or observed cancellation discard writes; callbacks never escape.
type CatalogRepository interface {
	Repository
	Create(context.Context, Entity, func(parentOwner string) error) (Entity, error)
	List(context.Context, ID, int64, int64, func(parentOwner string) error) ([]Entity, int64, error)
	Delete(context.Context, ID, func(Entity) error) error
}
