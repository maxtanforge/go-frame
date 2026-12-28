package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEntModuleFieldPolicy(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "internal", "ent")
	require.NoError(t, os.MkdirAll(target, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.org/shop\n"), 0600))
	for _, file := range []string{"product.go", "product_create.go", "product_update.go"} {
		b, err := os.ReadFile(filepath.Join("../../examples/database/ent/ent", file))
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(target, file), b, 0600))
	}
	base := []string{"--dir", dir, "--style", "domain", "--ent", "Product", "--read", "Name,Note", "--write", "Name,Note,Active,Price"}
	for _, bad := range [][]string{{"--write", "ID"}, {"--write", "UpdatedBy"}, {"--write", "unknown"}, {"--clear", "Name"}, {"--read", "Note,Note"}, {"--enum", "Price=1|1"}, {"--enum", "Price=1|9a"}, {"--soft-delete"}, {"--ent", "../Product"}} {
		args := append(append([]string{}, base...), bad...)
		require.Error(t, generateModuleTo(append(args, "products"), io.Discard))
		require.NoDirExists(t, filepath.Join(dir, "internal", "products"))
	}
	var preview bytes.Buffer
	args := append(base, "--clear", "Note")
	require.NoError(t, generateModuleTo(append(args, "--dry-run", "products"), &preview))
	require.Contains(t, filepath.ToSlash(preview.String()), "store/mapper_gen.go")
	require.NoDirExists(t, filepath.Join(dir, "internal", "products"))
	require.NoError(t, generateModuleTo(append(args, "products"), io.Discard))
	content, err := os.ReadFile(filepath.Join(dir, "internal", "products", "model", "vo.go"))
	require.NoError(t, err)
	require.NotContains(t, string(content), "Price")
	require.NotContains(t, string(content), "CreatedBy")
	require.ErrorIs(t, generateModuleTo(append(args, "products"), io.Discard), os.ErrExist)
}
