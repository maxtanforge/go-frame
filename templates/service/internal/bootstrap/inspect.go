package bootstrap

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"reflect"
	"strings"

	"github.com/maxtanforge/go-frame/health"
	"github.com/maxtanforge/go-frame/http/openapi"
	"github.com/maxtanforge/go-frame/http/router"
	"github.com/maxtanforge/go-frame/id"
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
			return errors.New("expected openapi export or openapi check <file>")
		}
		action, rest = rest[0], rest[1:]
		switch action {
		case "export":
		case "check":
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
	ids, err := id.NewSnowflake(s.Framework.ID.Node)
	if err != nil {
		return err
	}
	api, err := compileRoutes(s, slog.New(slog.DiscardHandler), checker, ids, dependencies{})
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
	var normalized [2]map[string]any
	for i, raw := range [][]byte{previous, current} {
		if !jsontext.Value(raw).IsValid() {
			return errors.New("invalid OpenAPI JSON")
		}
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		if err := decoder.Decode(&normalized[i]); err != nil {
			return err
		}
		info, ok := normalized[i]["info"].(map[string]any)
		if !ok {
			return errors.New("missing OpenAPI info")
		}
		version, ok := info["version"].(string)
		if !ok || strings.TrimSpace(version) == "" {
			return errors.New("expected a nonempty OpenAPI info.version string")
		}
		delete(info, "version")
	}
	if !reflect.DeepEqual(normalized[0], normalized[1]) {
		return errors.New("OpenAPI document changed; review the exported contract")
	}
	return nil
}
