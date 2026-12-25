package architecture_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The runnable template and full application should teach the same layout
// that the module generator creates. Small, single-file examples are exempt.
func TestExampleFeatureLayout(t *testing.T) {
	for _, feature := range []string{"examples/applications/api/internal/category", "templates/service/internal/greeting"} {
		for _, name := range []string{"router.go", "handler.go", "model/dto.go", "model/vo.go"} {
			p := filepath.Join("../..", feature, name)
			if f, err := os.Stat(p); err != nil || !f.Mode().IsRegular() {
				t.Errorf("missing example file %s", p)
			}
		}
	}
	for _, group := range []string{"applications", "http", "database", "infrastructure"} {
		dir := filepath.Join("../../examples", group)
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
				continue
			}
			p := filepath.Join(dir, entry.Name(), "README.md")
			if _, err := os.Stat(p); err != nil {
				t.Error(err)
			}
		}
	}
}

// Check local links into examples and links from example guides. Ignore Go
// generic calls in inline and fenced code, which can resemble Markdown links.
func TestExampleDocumentationPaths(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	code := regexp.MustCompile("(?s)```.*?```|`[^`\\n]*`")
	links := regexp.MustCompile(`\]\(([^)\s#]+)(?:#[^)]*)?\)`)
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && (strings.HasPrefix(d.Name(), ".") || d.Name() == "vendor" || d.Name() == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !strings.HasSuffix(path, ".md") || d.Name() == "CHANGELOG.md" {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		inExamples := strings.HasPrefix(path, filepath.Join(root, "examples")+string(filepath.Separator))
		for _, m := range links.FindAllStringSubmatch(code.ReplaceAllString(string(raw), ""), -1) {
			target := m[1]
			if strings.Contains(target, ":") || strings.HasPrefix(target, "/") || (!inExamples && !strings.Contains(target, "examples/")) {
				continue
			}
			dest := filepath.Join(filepath.Dir(path), filepath.FromSlash(target))
			if !strings.HasPrefix(dest, root+string(filepath.Separator)) {
				t.Errorf("%s links outside repository: %s", path, target)
				continue
			}
			if _, err := os.Stat(dest); err != nil {
				t.Errorf("%s: missing link %s", path, target)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
