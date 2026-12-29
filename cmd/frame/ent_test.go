package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func entFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	target := filepath.Join(dir, "internal", "ent")
	require.NoError(t, os.MkdirAll(target, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.org/shop\n"), 0600))
	for _, file := range []string{"product.go", "product_create.go", "product_update.go"} {
		b, err := os.ReadFile(filepath.Join("../../examples/database/ent/ent", file))
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(target, file), b, 0600))
	}
	return dir
}

func TestEntModuleFieldPolicy(t *testing.T) {
	dir := entFixture(t)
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

func TestEntModuleWireFields(t *testing.T) {
	dir := entFixture(t)
	path := filepath.Join(dir, "internal", "ent", "product.go")
	src, err := os.ReadFile(path)
	require.NoError(t, err)
	src = bytes.Replace(src, []byte(`json:"id,string"`), []byte(`json:"product_id,string"`), 1)
	src = bytes.Replace(src, []byte(`json:"price,omitempty"`), []byte(`json:"price,omitempty,string"`), 1)
	require.Contains(t, string(src), "product_id,string")
	require.Contains(t, string(src), "price,omitempty,string")
	require.NoError(t, os.WriteFile(path, src, 0600))
	generate := func(args ...string) error {
		base := []string{"--dir", dir, "--style", "domain", "--ent", "Product", "--write", "Price,Active", "--enum", "Price=0|1"}
		return generateModuleTo(append(base, args...), io.Discard)
	}
	target := filepath.Join(dir, "internal", "products")
	t.Run("custom ID stays reserved", func(t *testing.T) {
		require.Error(t, generate("--read", "ID,Price", "--dry-run", "products"))
		require.Error(t, generate("--read", "ID,Price", "products"))
		require.NoDirExists(t, target)
	})
	t.Run("string encoding follows the field", func(t *testing.T) {
		require.NoError(t, generate("--read", "Price,Active", "products"))
		for file, count := range map[string]int{"dto.go": 2, "vo.go": 1} {
			src, err := os.ReadFile(filepath.Join(target, "model", file))
			require.NoError(t, err)
			require.Equal(t, count, bytes.Count(src, []byte(`json:"price,string"`)), file)
			require.Equal(t, count, bytes.Count(src, []byte(`json:"active"`)), file)
			require.NotContains(t, string(src), "product_id")
		}
	})
}

func TestEntSeparateFields(t *testing.T) {
	dir := entFixture(t)
	run := func(args ...string) error {
		base := []string{"--dir", dir, "--style", "domain", "--ent", "Product"}
		return generateModuleTo(append(append(base, args...), "catalog"), io.Discard)
	}
	target := filepath.Join(dir, "internal/catalog")
	for _, tc := range [][]string{
		{"--write", "Name", "--list", "Name"},
		{"--read", "Name", "--create", "Name"},
		{"--write", "Name", "--read", "Name", "--list", "ID"},
		{"--write", "Name", "--read", "Name", "--list", "Name,Name"},
		{"--write", "Name", "--read", "Name", "--list="},
		{"--write", "Name", "--read", "Name", "--filter", "Note"},
		{"--write", "Name", "--read", "Name", "--filter", "Name,Name"},
		{"--write", "Name,Note", "--update", "Name", "--read", "Name", "--clear", "Note"},
		{"--write", "Name", "--read", "Name", "--update", "UpdatedBy"},
		{"--write", "Name", "--list", "Name", "--detail", "Missing"},
	} {
		require.Error(t, run(tc...), tc)
		require.NoDirExists(t, target)
	}
	require.NoError(t, run("--list", "Name,Price", "--detail", "Name,Note", "--create", "Name,Price", "--update", "Note,Price", "--clear", "Note", "--enum", "Price=1|2", "--filter", "Price"))
	file := func(path string) string {
		content, err := os.ReadFile(filepath.Join(target, path))
		require.NoError(t, err)
		return string(content)
	}
	store := file("store/store.go")
	require.Contains(t, store, "field.FieldID, field.FieldName, field.FieldPrice)")
	require.Contains(t, store, "field.FieldID, field.FieldName, field.FieldNote)")
	require.Contains(t, store, "field.PriceEQ(int64(*filter.Price))")
	vo := file("model/vo.go")
	require.Contains(t, vo, "type ListVO struct")
	require.Equal(t, 1, strings.Count(vo, "json:\"note\""))
	require.Equal(t, 1, strings.Count(vo, "json:\"price\""))
	mapper := file("store/mapper_gen.go")
	require.NotContains(t, mapper, "SetNillableName")
	require.NotContains(t, mapper, "SetNote(")
	require.Contains(t, mapper, "ClearNote()")
}

func TestEntFieldDefaults(t *testing.T) {
	dir := entFixture(t)
	args := []string{"--dir", dir, "--style", "domain", "--ent", "Product", "--write", "Name,Note", "--read", "Name,Note", "--list", "Name", "--update", "Note", "products"}
	require.NoError(t, generateModuleTo(args, io.Discard))
	data, err := os.ReadFile(filepath.Join(dir, "internal/products/store/mapper_gen.go"))
	require.NoError(t, err)
	require.Contains(t, string(data), "b.SetName(")
	require.NotContains(t, string(data), "SetNillableName")
	require.Contains(t, string(data), "domain.ListItem")
}

func TestEntReadOnlyEnum(t *testing.T) {
	dir := entFixture(t)
	base := []string{"--dir", dir, "--style", "domain", "--ent", "Product", "--write", "Name", "--enum", "Price=0|1"}
	require.Error(t, generateModuleTo(append(base, "--read", "Name", "products"), io.Discard))
	require.NoError(t, generateModuleTo(append(base, "--read", "Name,Price", "--filter", "Price", "products"), io.Discard))
	path := filepath.Join(dir, "internal", "products")
	entity, err := os.ReadFile(filepath.Join(path, "domain/entity.go"))
	require.NoError(t, err)
	require.Contains(t, string(entity), "type PriceValue int64")
	mapper, err := os.ReadFile(filepath.Join(path, "store/mapper_gen.go"))
	require.NoError(t, err)
	require.NotContains(t, string(mapper), "SetPrice(")
	require.NotContains(t, string(mapper), "SetNillablePrice(")
}
