// Package protocols demonstrates form binding and XML callbacks.
package protocols

import (
	"context"
	"errors"
	"net/http"

	"github.com/maxtanforge/go-frame/http/binding"
)

// QueryInput is a URL-encoded search form. Field names default to snake_case;
// the limit falls back to 20 only when the field is absent, not when it is 0.
type QueryInput struct {
	Keyword string `form:"keyword" v:"required,max=100" label:"关键词"`
	Limit   int    `form:"limit" d:"20" v:"gte=1,lte=100" label:"条数"`
}

// QueryResult is the response view of one search.
type QueryResult struct {
	Keyword string   `json:"keyword"`
	Limit   int      `json:"limit"`
	Matches []string `json:"matches"`
}

// NewQueryHandler answers an application/x-www-form-urlencoded search.
// binding.Form decodes and validates in one step, so the callback sees typed
// input only after every rule passed; failures answer 400 before it runs.
func NewQueryHandler(search func(context.Context, QueryInput) (QueryResult, error)) (http.Handler, error) {
	if search == nil {
		return nil, errors.New("query requires a search callback")
	}
	return binding.Form(func(ctx context.Context, input *QueryInput) (*QueryResult, error) {
		result, err := search(ctx, *input)
		if err != nil {
			return nil, err
		}
		return &result, nil
	})
}
