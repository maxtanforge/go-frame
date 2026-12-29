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

//go:embed scaffold/*.tmpl scaffold/patch/*.tmpl scaffold/ent/*.tmpl
var scaffold embed.FS
var moduleName = regexp.MustCompile("^[a-z][a-z0-9]{0,47}$")

func generateModule(args []string) error { return generateModuleTo(args, os.Stdout) }

func generateModuleTo(args []string, out io.Writer) (err error) {
	flags := flag.NewFlagSet("module", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	dir := flags.String("dir", ".", "module root")
	style := flags.String("style", "simple", "simple or domain")
	patch := flags.Bool("patch", false, "generate partial updates (domain only)")
	var ent entOptions
	flags.StringVar(&ent.Type, "ent", "", "generated entity in internal/ent (domain only)")
	flags.StringVar(&ent.Read, "read", "", "public Go fields, excluding ID")
	flags.StringVar(&ent.Write, "write", "", "writable Go fields")
	flags.StringVar(&ent.List, "list", "", "public list fields, defaults to --read")
	flags.StringVar(&ent.Detail, "detail", "", "public detail fields, defaults to --read")
	flags.StringVar(&ent.Create, "create", "", "creation fields, defaults to --write")
	flags.StringVar(&ent.Update, "update", "", "PATCH fields, defaults to --write")
	flags.StringVar(&ent.Filter, "filter", "", "exact filters from the list fields")
	flags.StringVar(&ent.Clear, "clear", "", "nullable fields that clients may clear")
	flags.StringVar(&ent.Enum, "enum", "", "signed integer choices, e.g. Status=1|2")
	flags.BoolVar(&ent.SoftDelete, "soft-delete", false, "generate Ent soft-delete registration")
	preview := flags.Bool("dry-run", false, "list files without writing")
	if err := flags.Parse(args); err != nil {
		return err
	}
	flags.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "list", "detail", "create", "update", "filter", "read", "write":
			if f.Value.String() == "" {
				err = fmt.Errorf("--%s requires at least one field", f.Name)
			}
		}
	})
	if err != nil {
		return err
	}
	if *style != "simple" && *style != "domain" {
		return errors.New("expected --style simple or domain")
	}
	if *patch && *style != "domain" {
		return errors.New("--patch requires --style domain")
	}
	if ent.Type == "" && ent != (entOptions{}) {
		return errors.New("field options require --ent")
	}
	if ent.Type != "" {
		if *style != "domain" {
			return errors.New("--ent requires --style domain")
		}
		*patch = true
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
	if *patch {
		parts = append(parts, "status", "patch_test")
	}
	listEntity, listVO := "Entity", "DetailVO"
	filterParam, filterArg, filterStub := "", "", ""
	if ent.Type != "" {
		model, err := ent.model(root, manifest.Module.Mod.Path, name)
		if err != nil {
			return err
		}
		if model.SplitRead {
			listEntity, listVO = "ListItem", "ListVO"
		}
		if len(model.Filters) > 0 {
			filterParam, filterArg, filterStub = "domain.Filter, ", "in.ToFilter(), ", "_ domain.Filter, "
		}
		files, err = model.render(target)
		if err != nil {
			return err
		}
		parts = []string{"router", "router_test", "handler", "service", "mapping", "mapping_test", "errors"}
	}
	paths := strings.NewReplacer("@name@", name, "@module@", manifest.Module.Mod.Path)
	exampleName := `,Name:"example"`
	if ent.Type != "" {
		exampleName = ""
	}
	replace := strings.NewReplacer(
		"@listEntity@", listEntity, "@listVO@", listVO,
		"@filterParam@", filterParam, "@filterArg@", filterArg, "@filterStub@", filterStub,
		"@exampleName@", exampleName, "@map@", mapper, "@entity@", entityPkg,
		"@extraimport@", entityImport, "@testimport@", testImport,
	)
	for _, f := range parts {
		dir := "scaffold/"
		if *patch {
			switch f {
			case "router", "router_test", "errors", "mapping", "mapping_test":
				// Shared by both domain variants.
			default:
				dir += "patch/"
			}
		}
		source, err := scaffold.ReadFile(dir + f + ".tmpl")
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
		case "repository", "command", "errors", "service_test", "status":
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
	var dirs []string
	for _, dir := range []string{"model", "domain", "store"} {
		for _, f := range files {
			if filepath.Dir(f.path) == filepath.Join(target, dir) {
				dirs = append(dirs, dir)
				break
			}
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
