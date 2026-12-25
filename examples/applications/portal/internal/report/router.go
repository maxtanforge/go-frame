// Package report registers the embedded portal's report methods.
package report

import (
	"net/http"
	"reflect"
	"time"

	"github.com/maxtanforge/go-frame/http/binding"
	"github.com/maxtanforge/go-frame/http/endpoint"
	"github.com/maxtanforge/go-frame/http/request"
	"github.com/maxtanforge/go-frame/http/router"
)

func noCache(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func Register(root *endpoint.Group) error {
	// The report group accepts numeric references without a float64 round trip.
	inputs := request.Options{}.WithInput(func(src request.Source, field reflect.StructField) request.InputRule {
		if src == request.JSON && field.Name == "Reference" && field.Type.Kind() == reflect.String {
			return request.InputRule{Input: "trim,accept=integer"}
		}
		return request.InputRule{}
	})
	h := &Handler{}
	reports := root.Group("/reports").Name("报表").Use(noCache)
	reports.AccessLog(router.RouteLog{SlowThreshold: 2 * time.Second})
	return reports.Binding(binding.Options{Limits: inputs}).BindMethods(h.Preview, h.Download)
}
