package download

import (
	"cmp"
	"context"
	"encoding/csv"
	"errors"
	"io"
	"strconv"

	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/pagination"
)

// Stock is ordered by its unique ID.
type Stock struct{ ID, Count int64 }

// StockExport streams a capped report. The fetcher must apply visibility
// rules on every batch and select IDs strictly greater than after.
func StockExport(fetch func(context.Context, *int64, int64) ([]Stock, error), limit int64) (respond.GeneratedFile, error) {
	if fetch == nil || limit <= 0 {
		return respond.GeneratedFile{}, errors.New("stock: source and positive limit required")
	}
	query := pagination.CursorQuery[Stock, int64]{
		Size: 500, MaxSize: 500, Key: func(s Stock) int64 { return s.ID }, Compare: cmp.Compare[int64], Fetch: fetch,
	}
	return respond.GeneratedFile{Name: "stock.csv", ContentType: "text/csv; charset=utf-8", Write: func(ctx context.Context, dst io.Writer) error {
		out := csv.NewWriter(dst)
		if err := out.Write([]string{"id", "count"}); err != nil {
			return err
		}
		result, err := query.WalkLimit(ctx, nil, limit, func(ctx context.Context, rows []Stock) error {
			for _, row := range rows {
				if err := ctx.Err(); err != nil {
					return err
				}
				if err := out.Write([]string{strconv.FormatInt(row.ID, 10), strconv.FormatInt(row.Count, 10)}); err != nil {
					return err
				}
			}
			out.Flush()
			return out.Error()
		})
		if err != nil {
			return err
		}
		if result.Truncated {
			if err := out.Write([]string{"truncated", strconv.FormatInt(result.Count, 10)}); err != nil {
				return err
			}
		}
		out.Flush()
		return out.Error()
	}}, nil
}
