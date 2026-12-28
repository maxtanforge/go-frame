package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"go/format"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/mod/modfile"
)

//go:embed scaffold/*.tmpl
var scaffold embed.FS
var moduleName = regexp.MustCompile("^[a-z][a-z0-9]{0,47}$")

func generateModule(args []string) error { return generateModuleTo(args, os.Stdout) }

func generateModuleTo(args []string, out io.Writer) (err error) {
	flags := flag.NewFlagSet("module", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	dir := flags.String("dir", ".", "module root")
	style := flags.String("style", "simple", "simple or domain")
	preview := flags.Bool("dry-run", false, "list files without writing")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *style != "simple" && *style != "domain" {
		return errors.New("expected --style simple or domain")
	}
	name := flags.Arg(0)
	if flags.NArg() != 1 || !moduleName.MatchString(name) || !filepath.IsLocal(name) || token.Lookup(name).IsKeyword() || name == "main" || name == "init" || name == "testdata" {
		return errors.New("expected a lowercase Go package name")
	}
	root, err := os.OpenRoot(*dir)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	data, err := root.ReadFile("go.mod")
	if err != nil {
		return err
	}
	manifest, err := modfile.ParseLax("go.mod", data, nil)
	if err != nil {
		return err
	}
	if manifest.Module == nil {
		return errors.New("go.mod has no module")
	}
	if err := validateImportPrefix(manifest.Module.Mod.Path + "/internal/" + name); err != nil {
		return err
	}
	target := filepath.Join("internal", name)
	var files []moduleFile
	parts := []string{"router", "handler", "dto", "vo", "router_test", "entity", "service"}
	mapper := ""
	entityPkg := "model"
	entityImport := ""
	testImport := "\"@module@/internal/@name@/model\""
	if *style == "domain" {
		mapper = "mapError"
		parts = append(parts, "mapping", "mapping_test", "repository", "command", "errors", "usecase", "service_test")
		entityPkg = "domain"
		entityImport = "\"@module@/internal/@name@/domain\""
		testImport = entityImport
	}
	paths := strings.NewReplacer("@name@", name, "@module@", manifest.Module.Mod.Path)
	replace := strings.NewReplacer("@map@", mapper, "@entity@", entityPkg, "@extraimport@", entityImport, "@testimport@", testImport)
	for _, f := range parts {
		source, err := scaffold.ReadFile("scaffold/" + f + ".tmpl")
		if err != nil {
			return err
		}
		formatted, err := format.Source([]byte(paths.Replace(replace.Replace(string(source)))))
		if err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
		rel := f + ".go"
		switch f {
		case "dto", "vo":
			rel = filepath.Join("model", rel)
		case "entity":
			rel = filepath.Join(entityPkg, rel)
		case "usecase":
			rel = filepath.Join("domain", "service.go")
		case "repository", "command", "errors", "service_test":
			rel = filepath.Join("domain", rel)
		}
		files = append(files, moduleFile{filepath.Join(target, rel), formatted})
	}
	if *preview {
		return previewFiles(root, target, files, out)
	}
	return writeModule(root, target, files)
}

type moduleFile struct {
	path string
	data []byte
}

func writeModule(root *os.Root, target string, files []moduleFile) (err error) {
	if err := root.MkdirAll("internal", 0755); err != nil {
		return err
	}
	dirs := []string{"model"}
	for _, f := range files {
		if filepath.Dir(f.path) == filepath.Join(target, "domain") {
			dirs = append(dirs, "domain")
			break
		}
	}
	return writeTree(root, target, dirs, files)
}

func writeTree(root *os.Root, target string, dirs []string, files []moduleFile) (err error) {
	// Reserve the whole directory before writing any generated files.
	if err := root.Mkdir(target, 0755); err != nil {
		return fmt.Errorf("cannot create %s: %w", target, err)
	}
	// Undo only entries this invocation created. Never remove an existing
	// module or recursively delete unrecognized files on failure.
	created := []string{target}
	defer func() {
		if err == nil {
			return
		}
		for i := len(created) - 1; i >= 0; i-- {
			if cleanupErr := root.Remove(created[i]); cleanupErr != nil && !errors.Is(cleanupErr, os.ErrNotExist) {
				err = errors.Join(err, cleanupErr)
			}
		}
	}()
	for _, sub := range dirs {
		dir := filepath.Join(target, sub)
		if err := root.Mkdir(dir, 0755); err != nil {
			return err
		}
		created = append(created, dir)
	}
	for _, f := range files {
		file, err := root.OpenFile(f.path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			return err
		}
		created = append(created, f.path)
		_, err = file.Write(f.data)
		if err = errors.Join(err, file.Close()); err != nil {
			return err
		}
	}
	return nil
}
