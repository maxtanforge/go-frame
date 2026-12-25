// Package document publishes only the selected operations of a compiled API.
package document

import (
	"net/http"

	"github.com/maxtanforge/go-frame/http/openapi"
)

// StockSpec builds a handler once. The caller decides who may read it.
func StockSpec(api openapi.Catalog) (http.Handler, error) {
	return openapi.NewHandler(api, openapi.Options{
		Title: "库存", Version: "v1", OperationIDs: []string{"stock.export"},
		FileMediaTypes: map[string]string{"stock.export": "text/csv"},
		ErrorEnvelope:  true, StrictResponses: true,
	})
}
