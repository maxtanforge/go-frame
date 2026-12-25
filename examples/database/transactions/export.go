package transactionexample

import (
	"context"
	"strings"

	"github.com/maxtanforge/go-frame/database"
	"github.com/maxtanforge/go-frame/pagination"
)

// ExportActive streams a filtered list using a unique, binary-ordered text ID.
// Inject a transaction for snapshot consistency when the database supports it.
func ExportActive(ctx context.Context, db database.Executor, size int64, consume func(context.Context, []string) error) error {
	query := pagination.CursorQuery[string, string]{
		Size: size, MaxSize: 2000,
		Key:     func(id string) string { return id },
		Compare: strings.Compare,
		Fetch: func(ctx context.Context, after *string, limit int64) ([]string, error) {
			statement := "SELECT id FROM orders WHERE active = 1"
			var args []any
			if after != nil {
				statement += " AND id > ?"
				args = append(args, *after)
			}
			rows, err := db.QueryContext(ctx, statement+" ORDER BY id LIMIT ?", append(args, limit)...)
			if err != nil {
				return nil, err
			}
			defer func() { _ = rows.Close() }()
			var ids []string
			for rows.Next() {
				var id string
				if err := rows.Scan(&id); err != nil {
					return nil, err
				}
				ids = append(ids, id)
			}
			return ids, rows.Err()
		},
	}
	return query.Walk(ctx, nil, consume)
}
