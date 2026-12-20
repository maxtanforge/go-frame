package main

import (
	"errors"
	"os"
	"path/filepath"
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
