// Command verify-integration checks go test -json evidence without printing test output.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

func main() {
	checks := []string{
		"database/mysql:TestIntegration",
		"database/mysql:TestRecoveryIntegration",
		"database/postgres:TestIntegration",
		"database/postgres:TestRecoveryIntegration",
		"redis:TestRedisIntegration",
		"redis:TestRecoveryIntegration",
		"redis:TestWindowCounterIntegration",
		"cache/redis:TestRedisCacheIntegration",
		"lock/redis:TestRedisLockIntegration",
		"examples/database/ent:TestIntegrationEnt",
		"examples/database/ent:TestIntegrationEnt/mysql",
		"examples/database/ent:TestIntegrationEnt/postgres",
		"examples/database/ent:TestIntegrationPostgresPageSnapshot",
		"examples/database/sql/internal/sqlstore:TestAuditHistoryIntegration",
		"examples/database/sql/internal/sqlstore:TestAuditHistoryIntegration/mysql",
		"examples/database/sql/internal/sqlstore:TestAuditHistoryIntegration/postgres",
		"examples/applications/api/internal/category/store:TestPostgresIntegration",
	}
	if err := verify(os.Stdin, checks); err != nil {
		fmt.Fprintln(os.Stderr, "::error::", err)
		os.Exit(1)
	}
}

func verify(r io.Reader, checks []string) error {
	const module = "github.com/maxtanforge/go-frame/"
	passed := make(map[string]bool, len(checks))
	dec := json.NewDecoder(r)
	failed := false
	for {
		var event struct{ Package, Test, Action string }
		err := dec.Decode(&event)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return errors.New("invalid integration test report")
		}
		switch event.Action {
		case "fail", "skip", "build-fail":
			failed = true
		case "pass":
			if pkg, ok := strings.CutPrefix(event.Package, module); ok && event.Test != "" {
				passed[pkg+":"+event.Test] = true
			}
		}
	}
	// Report only static identifiers, never database diagnostics or connection strings.
	var missing []string
	for _, check := range checks {
		if !passed[check] {
			missing = append(missing, check)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing successful integration tests: %s", strings.Join(missing, ", "))
	}
	if failed {
		return errors.New("integration report contains a failed or skipped test")
	}
	return nil
}
