package bootstrap

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maxtanforge/go-frame/app/command"
	"github.com/maxtanforge/go-frame/config"
)

func TestUnsupportedDatabaseDriverFailsBeforeStartup(t *testing.T) {
	env := map[string]string{
		"DATABASE_URL":    "private-connection",
		"DATABASE_DRIVER": "private-driver",
	}
	lookup := func(key string) (string, bool) { v, ok := env[key]; return v, ok }
	for _, args := range [][]string{
		{"config", "check"}, {"config", "explain"}, {"routes", "check"}, {"openapi", "export"},
		{"config", "check", "--set=framework.database.driver=private-override"},
	} {
		var out bytes.Buffer
		err := Execute(t.Context(), args, &out, lookup, command.BuildInfo{})
		var field *config.FieldError
		if !errors.As(err, &field) || field.Path != "framework.database.driver" || field.Rule != config.RuleChoice {
			t.Fatalf("%s: expected a database driver diagnostic", args[0])
		}
		source := "environment"
		if len(args) > 2 {
			source = "cli"
		}
		if field.Env != "DATABASE_DRIVER" || field.Source != source || strings.Contains(err.Error(), "private-") || out.Len() != 0 {
			t.Fatalf("%s: unsafe or incorrect preflight diagnostic", args[0])
		}
	}
	delete(env, "DATABASE_URL")
	if _, err := loadSettings(nil, lookup); err != nil {
		t.Fatalf("disabled database must ignore the driver: %v", err)
	}
	env["DATABASE_URL"] = "offline"
	for _, driver := range []string{"mysql", "postgres"} {
		env["DATABASE_DRIVER"] = driver
		if _, err := loadSettings(nil, lookup); err != nil {
			t.Fatalf("static check for %s: %v", driver, err)
		}
	}
}

func TestInspectRejectsFlagInPlaceOfBaseline(t *testing.T) {
	var out bytes.Buffer
	args := []string{"openapi", "check", "--set=framework.redis.password=private-value"}
	err := Execute(t.Context(), args, &out, func(string) (string, bool) { return "", false }, command.BuildInfo{})
	if err == nil || strings.Contains(err.Error(), "private-value") || out.Len() != 0 {
		t.Fatal("missing baseline must fail without echoing a configuration flag")
	}
}

func TestInspectCanceledDuringLoad(t *testing.T) {
	for _, args := range [][]string{
		{"config", "check"}, {"config", "explain"}, {"routes"}, {"routes", "check"},
		{"openapi", "export"}, {"openapi", "check", "missing.json"},
	} {
		ctx, cancel := context.WithCancel(t.Context())
		var out bytes.Buffer
		err := Execute(ctx, args, &out, func(string) (string, bool) {
			cancel()
			return "", false
		}, command.BuildInfo{})
		cancel()
		if !errors.Is(err, context.Canceled) || out.Len() != 0 {
			t.Errorf("%v: expected cancellation without output, got %v and %d bytes", args, err, out.Len())
		}
	}
}

func TestInspectRequiresContextAndOutput(t *testing.T) {
	lookup := func(string) (string, bool) { return "", false }
	var missing context.Context
	for _, args := range [][]string{{"routes"}, {"openapi", "export"}, {"config", "check"}} {
		if Execute(missing, args, &bytes.Buffer{}, lookup, command.BuildInfo{}) == nil {
			t.Errorf("%v: accepted nil context", args)
		}
		if Execute(t.Context(), args, nil, lookup, command.BuildInfo{}) == nil {
			t.Errorf("%v: accepted nil output", args)
		}
	}
}

func TestOpenAPICheckKeepsIntegerPrecision(t *testing.T) {
	a := []byte(`{"info":{"version":"one"},"maximum":9007199254740992}`)
	b := []byte(`{"maximum":9007199254740993,"info":{"version":"two"}}`)
	if compareDocuments(a, b) == nil {
		t.Fatal("numeric change was ignored")
	}
	if compareDocuments(a, append(a, b...)) == nil {
		t.Fatal("accepted trailing document")
	}
}

func TestOpenAPICheckOnlyIgnoresValidVersionChanges(t *testing.T) {
	current := []byte(`{"info":{"version":"new"},"paths":{}}`)
	if err := compareDocuments([]byte(`{ "paths": {}, "info": {"version":"old"} }`), current); err != nil {
		t.Fatal(err)
	}
	for name, baseline := range map[string]string{
		"missing":           `{"info":{},"paths":{}}`,
		"null":              `{"info":{"version":null},"paths":{}}`,
		"numeric":           `{"info":{"version":123},"paths":{}}`,
		"blank":             `{"info":{"version":"  "},"paths":{}}`,
		"duplicate":         `{"info":{"version":"old"},"paths":{"/lost":{}},"paths":{}}`,
		"escaped duplicate": `{"info":{"version":"old","\u0076ersion":"other"},"paths":{}}`,
		"invalid unicode":   `{"info":{"version":"\ud800"},"paths":{}}`,
	} {
		t.Run(name, func(t *testing.T) {
			if err := compareDocuments([]byte(baseline), current); err == nil {
				t.Fatal("invalid baseline accepted")
			}
		})
	}
}

func TestInspectCommands(t *testing.T) {
	var out bytes.Buffer
	run := func(args ...string) error {
		out.Reset()
		return Execute(t.Context(), args, &out, func(name string) (string, bool) { return "true", name == "METRICS_ENABLED" }, command.BuildInfo{Version: "test"})
	}
	if err := run("routes"); err != nil {
		t.Fatal(err)
	}
	var rows []routeRow
	if err := json.Unmarshal(out.Bytes(), &rows); err != nil {
		t.Fatal(err)
	}
	var greeting, metrics bool
	for _, row := range rows {
		if row.Path == "/greetings" {
			greeting = row.OperationID == "greeting.create" && row.Public && len(row.Required) == 1
		}
		if row.Path == "/metrics" {
			metrics = true
		}
	}
	if !greeting || !metrics {
		t.Fatal(out.String())
	}
	if err := run("routes", "check"); err != nil {
		t.Fatal(err)
	}
	if err := run("openapi", "export"); err != nil {
		t.Fatal(err)
	}
	if !json.Valid(out.Bytes()) || !strings.Contains(out.String(), "greeting.create") || strings.Contains(out.String(), "/metrics") {
		t.Fatal(out.String())
	}
	path := filepath.Join(t.TempDir(), "api.json")
	if err := os.WriteFile(path, bytes.ReplaceAll(out.Bytes(), []byte(`"test"`), []byte(`"previous"`)), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run("openapi", "diff", path); err != nil || strings.TrimSpace(out.String()) != "[]" {
		t.Fatalf("invalid diff: %v %s", err, out.String())
	}
	if err := run("openapi", "check", path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"info":{},"paths":{}}`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"openapi", "check", path}, {"openapi", "check"}, {"openapi", "bad"}, {"routes", "bad"}} {
		if err := run(args...); err == nil || out.Len() != 0 {
			t.Fatalf("%v: got %v %q", args, err, out.String())
		}
	}
}
