package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestModuleGeneration(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/local\n"), 0644); err != nil {
		t.Fatal(err)
	}
	run := func(name string) error { return generateModule([]string{"--dir", dir, name}) }
	for _, bad := range []string{"../x", "a/b", "map", "_skip", "main", "testdata"} {
		if run(bad) == nil {
			t.Fatal(bad)
		}
	}
	if err := run("orders"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "internal", "orders", "handler.go")
	if err := os.WriteFile(path, []byte("edited"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := run("orders"); !errors.Is(err, os.ErrExist) {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "edited" {
		t.Fatal("overwritten")
	}
}

func TestModuleHelp(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "frame.exe")
	if data, err := exec.CommandContext(t.Context(), "go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatal(err, string(data))
	}
	out, err := exec.CommandContext(t.Context(), bin, "module", "-h").CombinedOutput()
	if err != nil || !strings.Contains(string(out), "frame module") {
		t.Fatal(err, string(out))
	}
}

func TestModuleWriteFailureCanBeRetried(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	}()
	target := filepath.Join("internal", "orders")
	files := []moduleFile{{path: filepath.Join(target, "router.go"), data: []byte("first")}, {path: filepath.Join(target, "missing", "bad.go")}}
	if err := writeModule(root, target, files); err == nil {
		t.Fatal("expected failed write")
	}
	if err := writeModule(root, target, files[:1]); err != nil {
		t.Fatalf("module was left partially generated: %v", err)
	}
}
