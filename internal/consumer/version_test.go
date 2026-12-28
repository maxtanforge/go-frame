package consumer

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/mod/semver"
)

func stableRelease(version string) bool {
	return validVersion(version) && semver.Canonical(version) == version && semver.Prerelease(version) == ""
}

// Match the exact heading and section boundary used by release.yml. An
// "unreleased" section may precede the first versioned section.
func releaseNotesMatch(body, version string) bool {
	heading := "## [" + version + "]"
	var found, active, notes bool
	for line := range strings.SplitSeq(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(line, "## ") {
			active = line == heading
			if !found && strings.HasPrefix(line, "## [") && !active {
				return false
			}
			if active && found {
				return false
			}
			found = found || active
		} else if active && strings.TrimSpace(line) != "" {
			notes = true
		}
	}
	return notes
}

func TestStableReleaseAndNotes(t *testing.T) {
	for _, version := range []string{"v0.4.0-rc.1", "v0.4.0+build", "v0.04.0", "v0.4", "abc12345"} {
		if stableRelease(version) {
			t.Errorf("unstable VERSION accepted: %s", version)
		}
	}
	if !stableRelease("v0.4.0") {
		t.Fatal("stable release rejected")
	}
	for _, invalid := range []string{
		"## [v0.4.0] preview\n- item",
		"## [v0.4.0]\n   \n## [v0.3.3]\n- previous",
		"## [v0.4.0]\n- first\n## [v0.4.0]\n- duplicate",
		"## [v0.4.1]\n- later\n## [v0.4.0]\n- older",
	} {
		if releaseNotesMatch(invalid, "v0.4.0") {
			t.Errorf("invalid release notes accepted: %q", invalid)
		}
	}
	if !releaseNotesMatch("## 未发布\r\n\r\n## [v0.4.0]\r\n- fix\r\n## [v0.3.3]\r\n", "v0.4.0") {
		t.Fatal("valid release notes rejected")
	}
}

func TestReleaseVersionConsistency(t *testing.T) {
	repo := filepath.Join("..", "..")
	data, err := os.ReadFile(filepath.Join(repo, "VERSION"))
	if err != nil {
		t.Fatal(err)
	}
	version := strings.TrimSpace(string(data))
	if !stableRelease(version) {
		t.Fatalf("invalid VERSION %q", version)
	}
	notes, err := os.ReadFile(filepath.Join(repo, "CHANGELOG.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !releaseNotesMatch(string(notes), version) {
		t.Errorf("CHANGELOG.md must start its version history with one nonempty ## [%s] section", version)
	}
	const install = "go get github\\.com/maxtanforge/go-frame@([^\\s`]+)"
	for _, tc := range []struct{ file, pattern string }{
		{"templates/service/README.md", "当前模板固定 `([^`]+)`"},
		{"templates/service/README.md", install},
		{"README.md", install},
		{"examples/database/transactions/sqlitetest/go.mod", `(?m)^\s*(?:require\s+)?github\.com/maxtanforge/go-frame\s+(\S+)`},
		{"templates/service/go.mod", `(?m)^\s*(?:require\s+)?github\.com/maxtanforge/go-frame\s+(\S+)`},
		{"README.md", "当前版本为 `([^`]+)`"},
		{"docs/verification.md", "当前版本为 `([^`]+)`"},
	} {
		body, readErr := os.ReadFile(filepath.Join(repo, tc.file))
		if readErr != nil {
			t.Fatal(readErr)
		}
		match := regexp.MustCompile(tc.pattern).FindStringSubmatch(string(body))
		if len(match) != 2 || match[1] != version {
			t.Errorf("%s must match VERSION %s", tc.file, version)
		}
	}
}
