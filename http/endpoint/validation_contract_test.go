package endpoint_test

import (
	"context"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/maxtanforge/go-frame/http/binding"
	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/request"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/optional"
	"github.com/maxtanforge/go-frame/validation"
	"github.com/stretchr/testify/require"
)

type editInput struct {
	router.Meta `method:"PATCH" path:"/edit"`
	Basic       optional.Field[struct {
		Age optional.Field[int] `json:"age" v:"gte=0"`
	}] `json:"basic" nullable:"true"`
	Note optional.Field[string] `json:"note"`
}

func (q *editInput) Validate(c *validation.Context) {
	if !c.AnyPresent("Note", "Basic.Age") {
		c.Add("", "empty", "请至少修改一个字段")
	}
}

type prices []int

func (s prices) Validate(c *validation.Context) {
	if len(s) > 0 && s[0] <= 0 {
		c.Add("[0]", "min", "首项价格必须大于零")
	}
}

type priceInput struct {
	router.Meta `method:"POST" path:"/prices"`
	Prices      prices `json:"prices"`
}

func TestNestedAndSliceValidationHTTP(t *testing.T) {
	g := endpoint.NewGroup("/api")
	require.NoError(t, g.Bind(func(context.Context, *editInput) (string, error) { return "ok", nil }))
	api := buildAPI(t, g, func(context.Context, *priceInput) (string, error) { return "ok", nil }, nil)
	for _, tc := range []struct {
		method, path, body string
		status             int
		want               string
	}{
		{"PATCH", "edit", `{"note":"a"}`, 200, "ok"},
		{"PATCH", "edit", `{"note":"a","basic":null}`, 200, "ok"},
		{"PATCH", "edit", `{"basic":{"age":0}}`, 200, "ok"},
		{"PATCH", "edit", `{"basic":{"age":-1}}`, 400, "age不能小于"},
		{"PATCH", "edit", `{"basic":{"age":"bad"}}`, 400, "age格式不正确"},
		{"PATCH", "edit", `{"extra":1}`, 400, "请至少修改一个字段"},
		{"POST", "prices", `{"prices":[-1,3]}`, 400, "首项价格必须大于零"},
		{"POST", "prices", `{"prices":["oops",3]}`, 400, "prices格式不正确"},
		{"POST", "prices", `{"prices":[1,3]}`, 200, "ok"},
	} {
		t.Run(tc.body, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(tc.method, "/api/v1/"+tc.path, strings.NewReader(tc.body))
			r.Header.Set("Content-Type", "application/json")
			api.ServeHTTP(w, r)
			require.Equal(t, tc.status, w.Code, w.Body.String())
			require.Contains(t, w.Body.String(), tc.want)
		})
	}
}

func TestChildClearsOnlyInputSelector(t *testing.T) {
	type quantity struct {
		router.Meta `method:"POST" path:"/order"`
		Count       int `json:"count"`
	}
	limits := request.Options{MaxBytes: 20}.WithInput(func(request.Source, reflect.StructField) request.InputRule {
		return request.InputRule{Input: "accept=string"}
	})
	g := endpoint.NewGroup("/api").Binding(binding.Options{Limits: limits})
	save := func(context.Context, *quantity) (string, error) { return "ok", nil }
	require.NoError(t, g.Group("/typed").Binding(binding.Options{Limits: request.Options{}.WithInput(nil)}).Bind(save))
	api := buildAPI(t, g, save, nil)
	for _, tc := range []struct {
		path, body string
		status     int
	}{
		{"/api/typed/v1/order", `{"count":"2"}`, 400},
		{"/api/typed/v1/order", `{"count":2,"extra":123}`, 413},
		{"/api/v1/order", `{"count":"2"}`, 200},
	} {
		r := httptest.NewRequest("POST", tc.path, strings.NewReader(tc.body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		require.Equal(t, tc.status, w.Code)
	}
}

type AddressFields struct {
	City string `json:"city"`
}

func (a *AddressFields) Validate(c *validation.Context) {
	if a.City == "" {
		c.Add("City", "required", "请填写城市")
	}
}

func TestRejectAnonymousValidatorAtRegistration(t *testing.T) {
	type input struct {
		router.Meta   `method:"POST" path:"/address"`
		AddressFields `json:"address"`
	}
	_, err := request.Prepare[input](request.Options{Source: request.JSON})
	require.ErrorIs(t, err, request.ErrSchema)
	err = endpoint.NewGroup("/api").Bind(func(context.Context, *input) error { return nil })
	require.ErrorIs(t, err, validation.ErrSchema)
}
