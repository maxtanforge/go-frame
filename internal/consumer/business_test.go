package consumer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCopyBusinessFixtureRewritesOnlyImports(t *testing.T) {
	src := t.TempDir()
	code := "package business\nimport _ \"" + framework + "/examples/applications/api/internal/category\"\nvar literal = \"" + framework + "/examples/applications/api/internal/category\"\n"
	mustWrite(t, filepath.Join(src, "main.go"), []byte(code), 0600)
	dst := filepath.Join(t.TempDir(), "business")
	if err := copyBusinessFixture(src, dst); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dst, "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "import _ \"example.org/consumer/business/internal/category\"") || !strings.Contains(string(got), "var literal = \""+framework+"/examples/applications/api/internal/category\"") {
		t.Fatal(string(got))
	}
}

func TestBusinessFixtureIncludesModelReuse(t *testing.T) {
	root := t.TempDir()
	const rel = "examples/applications/api"
	require.NoError(t, os.MkdirAll(filepath.Join(root, rel), 0700))
	destination := func() string { return filepath.Join(t.TempDir(), "business") }
	require.NoError(t, copyBusinessExamples(root, rel, destination(), false))
	require.ErrorIs(t, copyBusinessExamples(root, rel, destination(), true), os.ErrNotExist)
	source := filepath.Join(root, "examples/applications/modelreuse")
	require.NoError(t, os.MkdirAll(source, 0700))
	code := "package modelreuse\nimport _ \"" + framework + "/convert\"\n"
	mustWrite(t, filepath.Join(source, "model_test.go"), []byte(code), 0600)
	dst := destination()
	require.NoError(t, copyBusinessExamples(root, rel, dst, true))
	got, err := os.ReadFile(filepath.Join(dst, "modelreuse", "model_test.go"))
	require.NoError(t, err)
	require.Equal(t, code, string(got))
}
