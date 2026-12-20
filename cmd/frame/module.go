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

func generateModule(args []string) (err error) {
	flags := flag.NewFlagSet("module", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	dir := flags.String("dir", ".", "module root")
	if err := flags.Parse(args); err != nil {
		return err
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
	target := filepath.Join("internal", name)
	var files []struct {
		path string
		data []byte
	}
	replace := strings.NewReplacer("@name@", name, "@module@", manifest.Module.Mod.Path)
	for _, f := range []string{"router", "handler", "dto", "vo", "router_test"} {
		source, err := scaffold.ReadFile("scaffold/" + f + ".tmpl")
		if err != nil {
			return err
		}
		formatted, err := format.Source([]byte(replace.Replace(string(source))))
		if err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
		rel := f + ".go"
		if f == "dto" || f == "vo" {
			rel = filepath.Join("model", rel)
		}
		files = append(files, struct {
			path string
			data []byte
		}{filepath.Join(target, rel), formatted})
	}
	if err := root.MkdirAll("internal", 0755); err != nil {
		return err
	}
	// Reserve the whole module before writing any generated files.
	if err := root.Mkdir(target, 0755); err != nil {
		return fmt.Errorf("cannot create %s: %w", target, err)
	}
	if err := root.Mkdir(filepath.Join(target, "model"), 0755); err != nil {
		return err
	}
	for _, f := range files {
		file, err := root.OpenFile(f.path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			return err
		}
		_, err = file.Write(f.data)
		if err = errors.Join(err, file.Close()); err != nil {
			return err
		}
	}
	return nil
}
