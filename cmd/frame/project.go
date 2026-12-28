package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
)

const frameworkPath = "github.com/maxtanforge/go-frame"

var serviceName = regexp.MustCompile("^[a-z][a-z0-9-]{0,62}$")

// Explicit paths prevent copying local credentials, build products or unrelated files.
var serviceFiles = []string{
	".gitignore", "go.mod", "config.yaml", "README.md", "docs/ent-crud.md", "cmd/api/main.go",
	"internal/bootstrap/app.go", "internal/bootstrap/command.go", "internal/bootstrap/config.go",
	"internal/bootstrap/http.go", "internal/bootstrap/inspect.go", "internal/bootstrap/resources.go",
	"internal/bootstrap/bootstrap_test.go", "internal/bootstrap/resources_test.go", "internal/bootstrap/inspect_test.go",
	"internal/greeting/errors.go", "internal/greeting/handler.go", "internal/greeting/handler_test.go",
	"internal/greeting/router.go", "internal/greeting/service.go", "internal/greeting/service_test.go",
	"internal/greeting/model/dto.go", "internal/greeting/model/vo.go",
}

// Generated imports always append a subpackage. Go strips vendor prefixes
// when resolving such imports, even for a module path ending in vendor.
func validateImportPrefix(prefix string) error {
	if err := module.CheckImportPath(prefix); err != nil {
		return err
	}
	if strings.Contains("/"+prefix+"/", "/vendor/") {
		return errors.New("generated import paths cannot contain a vendor directory")
	}
	return nil
}

func generateProject(args []string, out io.Writer) (err error) {
	flags := flag.NewFlagSet("new", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	dir := flags.String("dir", ".", "parent directory")
	template := flags.String("template", "templates/service", "service template")
	path := flags.String("module", "", "Go module path")
	preview := flags.Bool("dry-run", false, "preview files")
	if len(args) > 1 && !strings.HasPrefix(args[0], "-") {
		args = append(args[1:len(args):len(args)], args[0])
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	name := flags.Arg(0)
	if flags.NArg() != 1 || !serviceName.MatchString(name) || !filepath.IsLocal(name) {
		return errors.New("expected a lowercase service directory name")
	}
	if *path == "" {
		*path = name
	}
	if err := validateImportPrefix(*path); err != nil {
		return err
	}
	if *path == frameworkPath {
		return errors.New("service module must differ from framework")
	}
	source, err := os.OpenRoot(*template)
	if err != nil {
		return fmt.Errorf("service template (use --template): %w", err)
	}
	defer func() { err = errors.Join(err, source.Close()) }()
	dest, err := os.OpenRoot(*dir)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, dest.Close()) }()
	manifest, err := source.ReadFile("go.mod")
	if err != nil {
		return err
	}
	mod, err := modfile.Parse("go.mod", manifest, nil)
	if err != nil || mod.Module == nil || mod.Module.Mod.Path != "example.com/service" || len(mod.Replace) != 0 {
		return errors.New("expected a service template without module replacements")
	}
	var version string
	for _, dependency := range mod.Require {
		if dependency.Mod.Path == frameworkPath {
			version = dependency.Mod.Version
		}
	}
	if version == "" {
		return errors.New("missing template framework requirement")
	}
	if err := mod.AddModuleStmt(*path); err != nil {
		return err
	}
	manifest, err = mod.Format()
	if err != nil {
		return err
	}
	links := "](https://" + frameworkPath + "/blob/" + version + "/"
	var files []moduleFile
	for _, file := range serviceFiles {
		rel := filepath.FromSlash(file)
		info, err := source.Lstat(rel)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("expected regular template file %s", file)
		}
		data, err := source.ReadFile(rel)
		if err != nil {
			return err
		}
		switch file {
		case "go.mod":
			data = manifest
		case "README.md":
			data = []byte(strings.ReplaceAll(string(data), "](../../", links))
		case "docs/ent-crud.md":
			data = []byte(strings.ReplaceAll(string(data), "](../../../", links))
		case "config.yaml":
			data = []byte(strings.Replace(string(data), "    name: service", "    name: \""+name+"\"", 1))
		case "internal/bootstrap/config.go":
			data = []byte(strings.Replace(string(data), `defaults.Framework.Service.Name = "service"`, `defaults.Framework.Service.Name = "`+name+`"`, 1))
		}
		if strings.HasSuffix(file, ".go") {
			data = []byte(strings.ReplaceAll(string(data), "example.com/service/internal/", *path+"/internal/"))
		}
		files = append(files, moduleFile{filepath.Join(name, rel), data})
	}
	if *preview {
		return previewFiles(dest, name, files, out)
	}
	return writeTree(dest, name, []string{"cmd", "cmd/api", "docs", "internal", "internal/bootstrap", "internal/greeting", "internal/greeting/model"}, files)
}

func previewFiles(root *os.Root, target string, files []moduleFile, out io.Writer) error {
	if _, err := root.Lstat(target); err == nil {
		return os.ErrExist
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, file := range files {
		if _, err := fmt.Fprintln(out, filepath.ToSlash(file.path)); err != nil {
			return err
		}
	}
	return nil
}

func checkProject(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("check", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	dir := flags.String("dir", ".", "service root")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected check arguments")
	}
	if _, err := os.Stat(filepath.Join(*dir, "go.mod")); err != nil {
		return err
	}
	for _, args := range [][]string{{"test", "-count=1", "./..."}, {"vet", "./..."}} {
		cmd := exec.CommandContext(ctx, "go", args...)
		cmd.Dir = *dir
		cmd.Stdout, cmd.Stderr = out, out
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("go %s: %w", args[0], err)
		}
	}
	return nil
}

func runTool(ctx context.Context, name string, args []string, out io.Writer) error {
	switch name {
	case "module":
		return generateModuleTo(args, out)
	case "new":
		return generateProject(args, out)
	case "check":
		return checkProject(ctx, args, out)
	case "version":
		if len(args) != 0 {
			return errors.New("unexpected version arguments")
		}
		info, ok := debug.ReadBuildInfo()
		if !ok {
			return errors.New("build information unavailable")
		}
		_, err := fmt.Fprintln(out, "frame", info.Main.Version, info.GoVersion)
		return err
	default:
		return errors.New("unknown command")
	}
}
