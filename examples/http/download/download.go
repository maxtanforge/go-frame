// Package download streams a CSV file from an application-owned data source.
package download

import (
	"context"
	"encoding/csv"
	"errors"
	"io"
	"strconv"

	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/http/router"
)

// ExportReq declares the CSV download operation.
type ExportReq struct {
	router.Meta `method:"GET" path:"/export" operationId:"stock.export"`
}

// Walk calls yield synchronously and stops when it returns an error.
type Walk func(ctx context.Context, yield func(id, count int64) error) error

// Export defers traversal until the response writer is ready.
func (walk Walk) Export(context.Context, *ExportReq) (respond.GeneratedFile, error) {
	if walk == nil {
		return respond.GeneratedFile{}, errors.New("stock source required")
	}
	return respond.GeneratedFile{Name: "stock.csv", ContentType: "text/csv; charset=utf-8", Write: func(ctx context.Context, dst io.Writer) error {
		out := csv.NewWriter(dst)
		if err := out.Write([]string{"id", "count"}); err != nil {
			return err
		}
		if err := walk(ctx, func(id, count int64) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			return out.Write([]string{strconv.FormatInt(id, 10), strconv.FormatInt(count, 10)})
		}); err != nil {
			return err
		}
		out.Flush()
		return out.Error()
	}}, nil
}
