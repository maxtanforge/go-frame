package main

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"text/template"
)

type entOptions struct {
	Type, Read, Write, Clear, Enum string
	SoftDelete                     bool
}

type entField struct {
	Name, Wire, Type, Enum        string
	Pointer, Clear, StringEncoded bool
}

// Keep encoding separate from the wire name used to detect collisions.
// Omission options belong to the storage model, not the response contract.
func (f entField) JSONTag() string {
	if f.StringEncoded {
		return f.Wire + ",string"
	}
	return f.Wire
}

type entModel struct {
	Name, Module, Type, Package, IDType, Required string
	Fields, Public                                []entField
	SoftDelete                                    bool
}

// Parse only generated source. No schema code, hooks or migrations run here.
func readEnt(root *os.Root, file string) (*ast.File, error) {
	data, err := root.ReadFile(filepath.Join("internal", "ent", file+".go"))
	if err != nil {
		return nil, err
	}
	return parser.ParseFile(token.NewFileSet(), file, data, parser.SkipObjectResolution)
}

var wireName = regexp.MustCompile("^[a-z][a-zA-Z0-9_]*$")

func entColumns(file *ast.File, name string) (map[string]entField, error) {
	for _, obj := range file.Decls {
		decl, ok := obj.(*ast.GenDecl)
		if !ok || decl.Tok != token.TYPE {
			continue
		}
		for _, spec := range decl.Specs {
			ts := spec.(*ast.TypeSpec)
			st, ok := ts.Type.(*ast.StructType)
			if !ok || ts.Name.Name != name {
				continue
			}
			out := map[string]entField{}
			for _, field := range st.Fields.List {
				if len(field.Names) != 1 || !field.Names[0].IsExported() || field.Tag == nil {
					continue
				}
				tag, err := strconv.Unquote(field.Tag.Value)
				if err != nil {
					return nil, err
				}
				parts := strings.Split(reflect.StructTag(tag).Get("json"), ",")
				wire := parts[0]
				typ := field.Type
				ptr, nullable := typ.(*ast.StarExpr)
				if nullable {
					typ = ptr.X
				}
				id, ok := typ.(*ast.Ident)
				if !ok || !wireName.MatchString(wire) {
					continue
				}
				switch id.Name {
				case "string", "bool", "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64", "float32", "float64":
					key := field.Names[0].Name
					out[key] = entField{
						Name: key, Wire: wire, Type: id.Name, Pointer: nullable,
						StringEncoded: slices.Contains(parts[1:], "string"),
					}
				}
			}
			return out, nil
		}
	}
	return nil, errors.New("missing Ent entity")
}

func builderMethods(file *ast.File, builder string) map[string]bool {
	out := map[string]bool{}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv == nil || len(fn.Recv.List) != 1 {
			continue
		}
		ptr, ok := fn.Recv.List[0].Type.(*ast.StarExpr)
		if !ok {
			continue
		}
		if t, ok := ptr.X.(*ast.Ident); ok && t.Name == builder {
			out[fn.Name.Name] = true
		}
	}
	return out
}

func enumLiterals(field entField, raw string) (string, error) {
	if field.Pointer || !strings.HasPrefix(field.Type, "int") {
		return "", errors.New("enum requires a non-null signed integer")
	}
	bits := 32 // int choices must also fit 32-bit consumers.
	switch field.Type {
	case "int8":
		bits = 8
	case "int16":
		bits = 16
	case "int64":
		bits = 64
	}
	parts := strings.Split(raw, "|")
	seen := map[int64]bool{}
	for _, part := range parts {
		n, err := strconv.ParseInt(part, 10, bits)
		if err != nil || seen[n] || strconv.FormatInt(n, 10) != part {
			return "", errors.New("invalid or duplicate enum value")
		}
		seen[n] = true
	}
	return strings.Join(parts, ", "), nil
}

func (o entOptions) model(root *os.Root, mod, name string) (entModel, error) {
	m := entModel{Name: name, Type: o.Type, Module: mod, Package: strings.ToLower(o.Type), SoftDelete: o.SoftDelete}
	if !token.IsIdentifier(o.Type) || !ast.IsExported(o.Type) || !moduleName.MatchString(m.Package) || !filepath.IsLocal(m.Package) || name == "ent" {
		return m, errors.New("expected an exported Ent type and a separate feature name")
	}
	file, err := readEnt(root, m.Package)
	if err != nil {
		return m, err
	}
	columns, err := entColumns(file, o.Type)
	if err != nil {
		return m, err
	}
	id := columns["ID"]
	if id.Pointer || id.Type != "string" && id.Type != "int" && id.Type != "int64" {
		return m, errors.New("expected string, int or int64 ID")
	}
	m.IDType = id.Type
	create, err := readEnt(root, m.Package+"_create")
	if err != nil {
		return m, err
	}
	update, err := readEnt(root, m.Package+"_update")
	if err != nil {
		return m, err
	}
	createMethods := builderMethods(create, o.Type+"Create")
	updateMethods := builderMethods(update, o.Type+"UpdateOne")
	if o.SoftDelete {
		if !updateMethods["SetDeletedAt"] || !updateMethods["ClearDeletedAt"] {
			return m, errors.New("--soft-delete requires a deleted_at timestamp")
		}
		if _, err := root.Stat("internal/ent/intercept/intercept.go"); err != nil {
			return m, errors.New("--soft-delete requires Ent generation with --feature intercept")
		}
	}
	clearable := map[string]bool{}
	if o.Clear != "" {
		for _, k := range strings.Split(o.Clear, ",") {
			if clearable[k] || !columns[k].Pointer || !updateMethods["Clear"+k] {
				return m, fmt.Errorf("invalid clear field %q", k)
			}
			clearable[k] = true
		}
	}
	if o.Enum != "" {
		for _, item := range strings.Split(o.Enum, ",") {
			k, raw, _ := strings.Cut(item, "=")
			f, ok := columns[k]
			if !ok || f.Enum != "" || k == "ID" {
				return m, fmt.Errorf("invalid enum field %q", k)
			}
			f.Enum, err = enumLiterals(f, raw)
			if err != nil {
				return m, err
			}
			columns[k] = f
		}
	}
	writable := map[string]bool{}
	commands := map[string]bool{}
	inputs := map[string]bool{}
	var required []string
	for _, k := range strings.Split(o.Write, ",") {
		f, ok := columns[k]
		if !ok || writable[k] || !createMethods["Set"+k] || !updateMethods["SetNillable"+k] || systemField(k) {
			return m, fmt.Errorf("invalid writable field %q", k)
		}
		if inputs[f.Wire] || commands[k] || clearable[k] && commands["Clear"+k] {
			return m, fmt.Errorf("conflicting input field %q", k)
		}
		commands[k] = true
		inputs[f.Wire] = true
		if clearable[k] {
			commands["Clear"+k] = true
		}
		f.Clear = clearable[k]
		delete(clearable, k)
		if !f.Pointer {
			required = append(required, k)
		}
		writable[k] = true
		m.Fields = append(m.Fields, f)
	}
	if len(clearable) > 0 {
		return m, errors.New("clear fields must be writable")
	}
	for k, f := range columns {
		if f.Enum != "" && !writable[k] {
			return m, errors.New("enum fields must be writable")
		}
	}
	m.Required = strings.Join(required, ",")
	visible := map[string]bool{"id": true}
	for _, k := range strings.Split(o.Read, ",") {
		f, ok := columns[k]
		if !ok || k == "ID" || visible[f.Wire] {
			return m, fmt.Errorf("invalid public field %q", k)
		}
		visible[f.Wire] = true
		m.Public = append(m.Public, f)
	}
	return m, nil
}

func systemField(k string) bool {
	switch k {
	case "ID", "CreatedAt", "UpdatedAt", "DeletedAt", "CreatedBy", "UpdatedBy", "CreatedByName", "UpdatedByName", "CreatedByKind", "UpdatedByKind":
		return true
	}
	return false
}

func (m entModel) render(target string) ([]moduleFile, error) {
	var files []moduleFile
	for _, rel := range []string{"domain/entity", "domain/command", "domain/service", "model/dto", "model/vo", "store/mapper_gen", "store/store"} {
		file := "scaffold/ent/" + filepath.Base(rel) + ".tmpl"
		t, err := template.ParseFS(scaffold, file)
		if err != nil {
			return nil, err
		}
		var buf bytes.Buffer
		if err = t.Execute(&buf, m); err != nil {
			return nil, err
		}
		data, err := format.Source(buf.Bytes())
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		files = append(files, moduleFile{filepath.Join(target, rel+".go"), data})
	}
	return files, nil
}
