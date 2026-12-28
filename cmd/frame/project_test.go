package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestScaffoldsRejectVendoredImportsBeforeWriting(t *testing.T) {
	template := filepath.Join("..", "..", "templates", "service")
	for _, path := range []string{"vendor", "example.org/vendor/shop", "example.org/team/vendor"} {
		t.Run(path, func(t *testing.T) {
			dir := t.TempDir()
			for _, preview := range []string{"--dry-run", "--dry-run=false"} {
				args := []string{preview, "--dir", dir, "--template", template, "--module", path, "shop"}
				require.Error(t, generateProject(args, io.Discard))
				require.NoDirExists(t, filepath.Join(dir, "shop"))
			}
			require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module "+path+"\n"), 0644))
			require.Error(t, generateModuleTo([]string{"--dir", dir, "orders"}, io.Discard))
			require.NoDirExists(t, filepath.Join(dir, "internal"))
		})
	}
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.org/vendors\n"), 0644))
	for _, style := range []string{"simple", "domain"} {
		for _, preview := range []string{"--dry-run", "--dry-run=false"} {
			require.Error(t, generateModuleTo([]string{preview, "--dir", dir, "--style", style, "vendor"}, io.Discard))
			require.NoDirExists(t, filepath.Join(dir, "internal"))
		}
	}
	require.NoError(t, generateModuleTo([]string{"--dir", dir, "vendors"}, io.Discard))
}

func TestNewService(t *testing.T) {
	dir := t.TempDir()
	template := filepath.Join("..", "..", "templates", "service")
	args := []string{"--dir", dir, "--template", template, "--module", "example.org/team/ledger", "ledger"}
	var out bytes.Buffer
	require.NoError(t, generateProject(append([]string{"--dry-run"}, args...), &out))
	root := filepath.Join(dir, "ledger")
	require.Contains(t, out.String(), "cmd/api/main.go")
	require.NoDirExists(t, root)
	require.NoError(t, generateProject(args, &out))
	for _, name := range []string{"go.mod", "cmd/api/main.go", "internal/bootstrap/http.go"} {
		data, err := os.ReadFile(filepath.Join(root, name))
		require.NoError(t, err)
		require.Contains(t, string(data), "example.org/team/ledger")
		require.NotContains(t, string(data), "example.com/service")
	}
	for _, name := range []string{"config.yaml", "internal/bootstrap/config.go"} {
		data, err := os.ReadFile(filepath.Join(root, name))
		require.NoError(t, err)
		require.Contains(t, string(data), `"ledger"`)
	}
	doc, err := os.ReadFile(filepath.Join(root, "README.md"))
	require.NoError(t, err)
	require.NotContains(t, string(doc), "](../../")
	require.Contains(t, string(doc), "https://github.com/maxtanforge/go-frame/blob/")
	require.ErrorIs(t, generateProject(args, &out), os.ErrExist)
	for _, name := range []string{"../escape", "a/b", "bad name", "."} {
		require.Error(t, generateProject([]string{"--dir", dir, "--template", template, name}, &out))
	}
	require.Error(t, generateProject([]string{"--dir", dir, "--template", template, "--module", "../invalid", "bad"}, &out))
	require.NoDirExists(t, filepath.Join(dir, "bad"))
}

func TestDeveloperCommands(t *testing.T) {
	var out bytes.Buffer
	require.NoError(t, runTool(t.Context(), "version", nil, &out))
	require.Contains(t, out.String(), "frame ")
	dir := t.TempDir()
	require.Error(t, runTool(t.Context(), "check", []string{"--dir", dir}, &out))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.org/check\ngo 1.27.5\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "check.go"), []byte("package check\n"), 0644))
	t.Setenv("GOWORK", "off")
	require.NoError(t, runTool(t.Context(), "check", []string{"--dir", dir}, &out))
	require.Error(t, runTool(t.Context(), "unknown", nil, &out))
}

func TestModuleStyles(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/shop\n"), 0644))
	var out bytes.Buffer
	for _, style := range []string{"simple", "domain"} {
		name := "orders" + style
		args := []string{"--dir", dir, "--style", style, name}
		target := filepath.Join(dir, "internal", name)
		require.NoError(t, generateModuleTo(append([]string{"--dry-run"}, args...), &out))
		require.NoDirExists(t, target)
		require.NoError(t, generateModuleTo(args, &out))
		sub := "model"
		if style == "domain" {
			sub = style
		}
		require.FileExists(t, filepath.Join(target, sub, "entity.go"))
		require.FileExists(t, filepath.Join(target, "model", "dto.go"))
		if style == "domain" {
			require.NoFileExists(t, filepath.Join(target, "model", "entity.go"))
			for _, f := range []string{"service", "repository", "command", "errors"} {
				src, err := os.ReadFile(filepath.Join(target, "domain", f+".go"))
				require.NoError(t, err)
				require.NotContains(t, string(src), "/model\"")
			}
		}
		require.ErrorIs(t, generateModuleTo(args, &out), os.ErrExist)
	}
	require.Error(t, generateModuleTo([]string{"--dir", dir, "--style", "unknown", "test"}, &out))
}

func TestDomainPatchModule(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.org/shop\n"), 0644))
	require.Error(t, generateModuleTo([]string{"--dir", dir, "--patch", "items"}, io.Discard))
	require.NoDirExists(t, filepath.Join(dir, "internal"))
	args := []string{"--dir", dir, "--style", "domain", "--patch"}
	var out bytes.Buffer
	require.NoError(t, generateModuleTo(append(args, "--dry-run", "items"), &out))
	require.NoDirExists(t, filepath.Join(dir, "internal"))
	target := filepath.Join(dir, "internal", "items")
	require.NoError(t, generateModuleTo(append(args, "items"), io.Discard))
	for _, file := range []string{"domain/command.go", "domain/status.go", "domain/entity.go", "domain/service_test.go", "model/dto.go", "model/vo.go", "patch_test.go"} {
		require.Contains(t, filepath.ToSlash(out.String()), "internal/items/"+file)
		require.FileExists(t, filepath.Join(target, file))
	}
	require.NoFileExists(t, filepath.Join(target, "model", "entity.go"))
	require.ErrorIs(t, generateModuleTo(append(args, "items"), io.Discard), os.ErrExist)
}
