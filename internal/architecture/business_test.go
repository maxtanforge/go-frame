package architecture_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Bootstrap assembles modules. Other modules may consume public use cases
// but never another feature's concrete store or repository.
func crossesStore(from, to string) bool {
	source, _, _ := strings.Cut(from, "/")
	target, part, _ := strings.Cut(to, "/")
	layer, _, _ := strings.Cut(part, "/")
	return source != "bootstrap" && source != target && (layer == "store" || layer == "repository")
}
func TestBusinessStoreBoundary(t *testing.T) {
	if !crossesStore("profile/http", "category/store") || crossesStore("profile", "profile/store") || crossesStore("bootstrap", "category/store") {
		t.Fatal("broken store rule")
	}
	root := "../../examples/applications/api/internal"
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		for _, imp := range parsed.Imports {
			target, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			if to, local := strings.CutPrefix(target, module+"examples/applications/api/internal/"); local && crossesStore(filepath.ToSlash(rel), to) {
				t.Errorf("%s imports %s: only bootstrap may wire another module's store", rel, target)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
