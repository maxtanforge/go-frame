package bootstrap

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/maxtanforge/go-frame/health"
	"github.com/maxtanforge/go-frame/http/openapi"
	"github.com/maxtanforge/go-frame/http/router"
)

// Keep the local report separate from the public OpenAPI selection.
// Never serialize labels, request capture settings or default values here.
type routeRow struct {
	Method          string        `json:"method"`
	Path            string        `json:"path"`
	Public          bool          `json:"public"`
	ResourceAccess  bool          `json:"resource_access"`
	OperationID     string        `json:"operation_id,omitempty"`
	Execution       []router.Step `json:"execution,omitempty"`
	SlowThresholdMS float64       `json:"slow_threshold_ms,omitempty"`
	Required        []string      `json:"required,omitempty"`
}

func routeRows(api openapi.Catalog) []routeRow {
	policies := api.Policies()
	rows := make([]routeRow, 0, len(policies))
	for _, p := range policies {
		row := routeRow{Method: p.Method, Path: p.Path, Public: p.Public, ResourceAccess: p.ResourceAccess, Execution: p.Execution}
		if c := p.Contract; c != nil {
			row.OperationID = c.OperationID
			row.SlowThresholdMS = float64(c.AccessLog.SlowThreshold) / 1e6
			for _, field := range c.Parameters {
				if field.Required() {
					row.Required = append(row.Required, field.Source+"."+field.Name)
				}
			}
		}
		rows = append(rows, row)
	}
	return rows
}

func inspect(ctx context.Context, args []string, out io.Writer, lookup func(string) (string, bool), version string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	action, rest := args[0], args[1:]
	baseline := ""
	if action == "routes" {
		if len(rest) > 0 && rest[0] == "check" {
			action, rest = "check", rest[1:]
		}
	} else {
		if len(rest) == 0 {
			return errors.New("expected openapi export, check <file> or diff <file>")
		}
		action, rest = rest[0], rest[1:]
		switch action {
		case "export":
		case "check", "diff":
			// A misplaced configuration flag may carry a secret. Never pass it
			// to ReadFile, whose path errors include the entire argument.
			if len(rest) == 0 || rest[0] == "" || strings.HasPrefix(rest[0], "-") {
				return errors.New("expected OpenAPI baseline file")
			}
			baseline, rest = rest[0], rest[1:]
		default:
			return errors.New("unknown openapi command")
		}
	}
	loaded, err := loadSettings(rest, lookup)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	s := loaded.Value
	checker, err := health.New(health.Options{})
	if err != nil {
		return err
	}
	api, err := compileRoutes(s, slog.New(slog.DiscardHandler), checker, dependencies{})
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if action == "routes" {
		return json.NewEncoder(out).Encode(routeRows(api))
	}
	if version == "" {
		version = "dev"
	}
	doc, err := openapi.Generate(api, openapi.Options{
		Title: s.Framework.Service.Name, Version: version, StrictResponses: true, ErrorEnvelope: true,
		OperationIDs: []string{"greeting.create"},
	})
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if action == "export" {
		_, err = fmt.Fprintln(out, string(doc))
		return err
	}
	if baseline != "" {
		previous, err := os.ReadFile(baseline)
		if err != nil {
			return err
		}
		if action == "diff" {
			changes, err := openapi.Compare(previous, doc)
			if err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			return json.NewEncoder(out).Encode(changes)
		}
		if err = compareDocuments(previous, doc); err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	_, err = fmt.Fprintln(out, "route contracts valid")
	return err
}

// Ignore formatting, object order and the service build version. Any other
// change needs review, including additions that may be backward compatible.
func compareDocuments(previous, current []byte) error {
	changes, err := openapi.Compare(previous, current)
	if err != nil {
		return err
	}
	if len(changes) > 0 {
		return fmt.Errorf("OpenAPI document changed (%s), review the exported contract", changes[0].Kind)
	}
	return nil
}
