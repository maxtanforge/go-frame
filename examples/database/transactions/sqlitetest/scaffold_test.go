package sqlitetest_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Exercise the published CLI layout with real Ent output in a disposable
// module. The SQLite driver stays outside the frame runtime dependency graph.
func TestEntScaffold(t *testing.T) {
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	temp := t.TempDir()
	copyFile := func(from, to string) {
		t.Helper()
		data, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		dest := filepath.Join(temp, to)
		if err = os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(dest, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(dir, bin string, args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), bin, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOWORK=off")
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %v\n%s", args, err, b)
		}
	}
	fixture := filepath.Join(root, "examples/database/ent/testdata/catalog")
	copyFile(filepath.Join(fixture, "product.go"), "internal/ent/schema/product.go")
	copyFile("go.mod", "go.mod")
	copyFile("go.sum", "go.sum")
	run(temp, "go", "mod", "edit", "-module=example.org/catalog", "-replace=github.com/maxtanforge/go-frame="+filepath.ToSlash(root))
	tool := filepath.Join(temp, "ent")
	if runtime.GOOS == "windows" {
		tool += ".exe"
	}
	run(root, "go", "build", "-o", tool, "entgo.io/ent/cmd/ent")
	run(temp, tool, "generate", "--feature", "intercept", "./internal/ent/schema")
	run(root, "go", "run", "./cmd/frame", "module", "--dir", temp, "--style", "domain", "--ent", "Product", "--write", "Name,Status,Note,Active,Amount", "--read", "Name,Status,Note,Active,Amount", "--clear", "Note,Amount", "--enum", "Status=0|1", "--soft-delete", "products")
	run(root, "go", "run", "./cmd/frame", "module", "--dir", temp, "--style", "domain", "--ent", "Product",
		"--list", "Name,Status,Active", "--detail", "Name,Note,Status,Active,Amount", "--filter", "Status,Active",
		"--create", "Name,Status,Active,Note", "--update", "Status,Active,Note", "--clear", "Note", "--enum", "Status=0|1", "--soft-delete", "catalog")
	copyFile(filepath.Join(fixture, "projection_test.go"), "internal/catalog/projection_test.go")
	copyFile(filepath.Join(fixture, "store_test.go"), "internal/products/store_test.go")
	for _, file := range []string{"model/vo.go", "model/dto.go", "store/mapper_gen.go"} {
		content, err := os.ReadFile(filepath.Join(temp, "internal/products", file))
		if err != nil || strings.Contains(string(content), "Secret") {
			t.Fatalf("projection %s: %v", file, err)
		}
	}
	run(temp, "go", "test", "-mod=readonly", "-count=1", "./internal/products/...", "./internal/catalog/...")
}
