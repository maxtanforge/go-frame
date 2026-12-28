package bootstrap

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maxtanforge/go-frame/app/command"
)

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
