// Package routing demonstrates an authenticated, paginated route.
package routing

import (
	"context"
	"errors"
	"reflect"
	"strconv"

	"github.com/maxtanforge/go-frame/auth/principal"
	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/httperror"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/pagination"
	operationhttp "github.com/maxtanforge/go-frame/telemetry/operation/http"
	"github.com/maxtanforge/go-frame/validation"
)

// Business errors are mapped by cause, never by their diagnostic text.
var (
	ErrInvalid   = errors.New("transaction: invalid input")
	ErrForbidden = errors.New("transaction: access denied")
	ErrNotFound  = errors.New("transaction: account not found")
)

// Query contains business values, without HTTP DTOs or request objects.
type Query struct {
	Account int64
	Window  pagination.Window
	Sort    string
}

// Transaction is a business snapshot; the HTTP response selects public fields.
type Transaction struct {
	ID     int64
	Amount int64
	Owner  string
}

// Result includes an explicitly obtained total, without assuming a shared
// database snapshot between the count and records queries.
type Result struct {
	Records []Transaction
	Total   int64
}

// Service owns account access checks and explicitly chooses its query executor
// and transaction scope. This HTTP example supplies no persistence implementation.
type Service interface {
	List(context.Context, string, Query) (Result, error)
}

// ListReq combines a path identifier with a bounded query window.
type ListReq struct {
	router.Meta `method:"GET" path:"/accounts/{account}/transactions" operationId:"transaction.list"`
	Account     string `path:"account"`
	pagination.Input
	Sort string `query:"sort" d:"created_at"`
}

func parseAccount(raw string) (int64, error) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 || strconv.FormatInt(id, 10) != raw {
		return 0, ErrInvalid
	}
	return id, nil
}

// Validate checks canonical account IDs and the sort allowlist.
func (p *ListReq) Validate(c *validation.Context) {
	if c.Valid("Account") {
		if _, err := parseAccount(p.Account); err != nil {
			c.Add("Account", "canonical_id", "account must be a canonical positive integer")
		}
	}
	if c.Valid("Sort") && p.Sort != "created_at" && p.Sort != "amount" {
		c.Add("Sort", "sort", "sort must be created_at or amount")
	}
}

// transactionResponse is the explicit public whitelist. Owner stays private;
// transaction IDs remain exact decimal strings even above JavaScript precision.
type transactionResponse struct {
	ID     string `json:"id"`
	Amount int64  `json:"amount"`
}

func nilService(s Service) bool {
	v := reflect.ValueOf(s)
	switch v.Kind() {
	case reflect.Invalid:
		return true
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	}
	return false
}

// Routes binds the DTO once. The authenticated router supplies the principal.
func Routes(service Service) ([]router.Route, error) {
	if nilService(service) {
		return nil, errors.New("transaction service required")
	}
	g := endpoint.NewGroup("").WithoutVersion().RequireAuth().Operation(operationhttp.Metadata{ResourceType: "transaction"})
	if err := g.Bind(func(ctx context.Context, in *ListReq) (*pagination.Page[transactionResponse], error) {
		result, err := list(ctx, service, in)
		if err != nil {
			return nil, httpError(err)
		}
		return result, nil
	}); err != nil {
		return nil, err
	}
	group, err := g.BuildNamed("transactions")
	if err != nil {
		return nil, err
	}
	return group.Routes, nil
}

func list(ctx context.Context, service Service, input *ListReq) (*pagination.Page[transactionResponse], error) {
	p, err := principal.Require(ctx)
	if err != nil {
		return nil, err
	}
	account, err := parseAccount(input.Account)
	if err != nil {
		return nil, err
	}
	window, err := input.Window()
	if err != nil {
		return nil, ErrInvalid
	}
	result, err := service.List(ctx, p.ID, Query{Account: account, Window: window, Sort: input.Sort})
	if err != nil {
		return nil, err
	}
	rows := make([]transactionResponse, len(result.Records))
	for i, record := range result.Records {
		rows[i] = transactionResponse{ID: strconv.FormatInt(record.ID, 10), Amount: record.Amount}
	}
	page, err := pagination.NewPage(rows, window, result.Total)
	if err != nil {
		return nil, err
	}
	return &page, nil
}

func httpError(err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	status, code, message := 500, 50001, "internal server error"
	switch {
	case errors.Is(err, ErrInvalid):
		status, code, message = 400, 40001, "invalid transaction input"
	case errors.Is(err, principal.ErrUnauthenticated):
		status, code, message = 401, 40101, "authentication required"
	case errors.Is(err, ErrForbidden):
		status, code, message = 403, 40301, "transaction access denied"
	case errors.Is(err, ErrNotFound):
		status, code, message = 404, 40401, "account not found"
	}
	return &httperror.Error{Status: status, Code: code, Message: message, Err: err}
}
