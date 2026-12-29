package document

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strconv"
	"strings"

	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/httperror"
	"github.com/maxtanforge/go-frame/http/openapi"
	"github.com/maxtanforge/go-frame/http/respond"
	"github.com/maxtanforge/go-frame/http/router"
)

type quoteRequest struct {
	router.Meta `method:"POST" path:"/preview" operationId:"quote.preview"`
	Price       string `json:"price" input:"trim,accept=number" v:"present"`
}

type quoteStatus int

const (
	draft quoteStatus = iota
	confirmed
)

func (quoteStatus) EnumValues() []quoteStatus { return []quoteStatus{draft, confirmed} }

// Prices in this example are non-negative, at most eight whole digits and two
// fractional digits. The wire representation is always a decimal string.
type cents uint64

func (c cents) MarshalText() ([]byte, error) { return fmt.Appendf(nil, "%d.%02d", c/100, c%100), nil }

type quoteVO struct {
	Price  cents       `json:"price"`
	Status quoteStatus `json:"status"`
}

var (
	errPrice     = errors.New("invalid price")
	errPrecision = errors.New("too many decimal places")
)

func preview(_ context.Context, in *quoteRequest) (quoteVO, error) {
	whole, fraction, point := strings.Cut(in.Price, ".")
	if whole == "" || len(whole) > 8 || point && fraction == "" {
		return quoteVO{}, errPrice
	}
	if len(fraction) > 2 {
		return quoteVO{}, errPrecision
	}
	digits := whole + fraction + strings.Repeat("0", 2-len(fraction))
	value, err := strconv.ParseUint(digits, 10, 64)
	if err != nil {
		return quoteVO{}, errPrice
	}
	return quoteVO{Price: cents(value), Status: draft}, nil
}

// QuoteAPI uses the same status-only errors for requests and their documentation.
func QuoteAPI() (*router.Declared, []byte, error) {
	mapper, err := httperror.NewStatusMapper(
		httperror.Rule{Target: errPrice, Status: http.StatusBadRequest, Message: "金额无效"},
		httperror.Rule{Target: errPrecision, Status: http.StatusBadRequest, Message: "金额最多保留两位小数"},
	)
	if err != nil {
		return nil, nil, err
	}
	g := endpoint.NewGroup("/quotes")
	if err = g.Bind(preview); err != nil {
		return nil, nil, err
	}
	group, err := g.Build()
	if err != nil {
		return nil, nil, err
	}
	api, err := router.NewDeclared(nil, router.DeclaredOptions{
		Router: router.Options{Errors: &respond.ErrorPolicy{MapError: mapper.MapError}}, Groups: []router.Group{group},
	})
	if err != nil {
		return nil, nil, err
	}
	doc, err := openapi.Generate(api, openapi.Options{
		Title: "报价预览", Version: "1", OperationIDs: []string{"quote.preview"},
		ErrorEnvelope: true, BusinessErrors: map[string]*httperror.Mapper{"quote.preview": mapper},
		StrictResponses: true, IncludeEnums: true,
		ResponseScalars: map[reflect.Type]string{reflect.TypeFor[cents](): "string"},
		ResponseEnums:   []reflect.Type{reflect.TypeFor[quoteStatus]()},
	})
	if err != nil {
		return nil, nil, err
	}
	return api, doc, nil
}
