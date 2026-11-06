// Command specgen generates a manifest of the HCL-tagged structs in the
// Nomad api package.
//
// The manifest is checked into the repository so that tests can compare the
// language server schemas with the Nomad specification without needing a Nomad
// checkout. Generate it from a checkout of the release pinned in
// internal/nomad/version.go:
//
//	go run ./tools/specgen -nomad-dir /path/to/nomad
//
// Use -out to write the manifest somewhere other than the default path.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"github.com/loczek/nomad-ls/internal/nomad"
)

type manifest struct {
	Nomad   manifestNomad              `json:"nomad"`
	Package string                     `json:"package"`
	Structs map[string]*manifestStruct `json:"structs"`
}

type manifestNomad struct {
	Version    string `json:"version"`
	Date       string `json:"date"`
	Tag        string `json:"tag"`
	Commit     string `json:"commit"`
	ReleaseURL string `json:"release_url"`
	RepoURL    string `json:"repo_url"`
	DocsURL    string `json:"docs_url"`
}

type manifestStruct struct {
	Name   string          `json:"name"`
	Doc    string          `json:"doc,omitempty"`
	Fields []manifestField `json:"fields"`
}

type manifestField struct {
	Field          string `json:"field"`
	HCL            string `json:"hcl"`
	Kind           string `json:"kind"`
	GoType         string `json:"go_type"`
	UnderlyingType string `json:"underlying_type"`
	Optional       bool   `json:"optional"`
	Required       bool   `json:"required"`
	Label          bool   `json:"label"`
	Deprecated     bool   `json:"deprecated"`
	Doc            string `json:"doc,omitempty"`
}

func main() {
	nomadDir := flag.String("nomad-dir", "", "path to a Nomad source checkout at the pinned release")
	out := flag.String("out", filepath.Join("internal", "schema", "testdata", "nomad_v"+nomad.SpecVersion+".json"), "output path for the manifest")
	flag.Parse()

	if *nomadDir == "" {
		fmt.Fprintln(os.Stderr, "specgen: -nomad-dir is required")
		flag.Usage()
		os.Exit(2)
	}

	if err := run(*nomadDir, *out); err != nil {
		fmt.Fprintf(os.Stderr, "specgen: %v\n", err)
		os.Exit(1)
	}
}

func run(nomadDir, outPath string) error {
	apiDir := filepath.Join(nomadDir, "api")
	info, err := os.Stat(apiDir)
	if err != nil {
		return fmt.Errorf("read Nomad api package: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", apiDir)
	}

	warnAboutCheckout(nomadDir)

	fset := token.NewFileSet()
	files, err := parseAPIFiles(fset, apiDir)
	if err != nil {
		return err
	}

	typeDecls := collectTypeDecls(files)
	structs := collectStructs(fset, files, typeDecls)

	m := manifest{
		Nomad: manifestNomad{
			Version:    nomad.SpecVersion,
			Date:       nomad.SpecDate,
			Tag:        nomad.SpecTag,
			Commit:     nomad.SpecCommit,
			ReleaseURL: nomad.SpecReleaseURL,
			RepoURL:    nomad.SpecRepoURL,
			DocsURL:    nomad.SpecDocsURL,
		},
		Package: "github.com/hashicorp/nomad/api",
		Structs: structs,
	}

	if err := writeManifest(outPath, m); err != nil {
		return err
	}

	fmt.Printf("wrote %s (%d structs)\n", outPath, len(structs))

	return nil
}

func parseAPIFiles(fset *token.FileSet, apiDir string) ([]*ast.File, error) {
	entries, err := os.ReadDir(apiDir)
	if err != nil {
		return nil, fmt.Errorf("read api directory: %w", err)
	}

	var files []*ast.File
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}

		path := filepath.Join(apiDir, name)
		file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
		files = append(files, file)
	}

	if len(files) == 0 {
		return nil, fmt.Errorf("no Go files found in %s", apiDir)
	}

	return files, nil
}

func collectTypeDecls(files []*ast.File) map[string]ast.Expr {
	decls := make(map[string]ast.Expr)
	for _, file := range files {
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.TYPE {
				continue
			}
			for _, spec := range gen.Specs {
				typeSpec, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				decls[typeSpec.Name.Name] = typeSpec.Type
			}
		}
	}
	return decls
}

func collectStructs(fset *token.FileSet, files []*ast.File, typeDecls map[string]ast.Expr) map[string]*manifestStruct {
	structs := make(map[string]*manifestStruct)

	for _, file := range files {
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.TYPE {
				continue
			}
			for _, spec := range gen.Specs {
				typeSpec, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				structType, ok := typeSpec.Type.(*ast.StructType)
				if !ok {
					continue
				}

				fields := collectFields(fset, structType, typeDecls)
				if len(fields) == 0 {
					continue
				}

				structs[typeSpec.Name.Name] = &manifestStruct{
					Name:   typeSpec.Name.Name,
					Doc:    docText(typeSpec.Doc),
					Fields: fields,
				}
			}
		}
	}

	return structs
}

func collectFields(fset *token.FileSet, structType *ast.StructType, typeDecls map[string]ast.Expr) []manifestField {
	fields := make([]manifestField, 0, len(structType.Fields.List))

	for _, field := range structType.Fields.List {
		if len(field.Names) == 0 {
			continue
		}

		tag := hclTag(field)
		if tag == "" || tag == "-" {
			continue
		}

		name, kind, optional := parseHCLTag(tag)
		deprecatedDoc := docText(field.Doc)
		if deprecatedDoc == "" {
			deprecatedDoc = docText(field.Comment)
		}

		for _, fieldName := range field.Names {
			if !ast.IsExported(fieldName.Name) {
				continue
			}

			fields = append(fields, manifestField{
				Field:          fieldName.Name,
				HCL:            name,
				Kind:           kind,
				GoType:         exprString(fset, field.Type),
				UnderlyingType: underlyingType(fset, field.Type, typeDecls),
				Optional:       optional,
				Required:       !optional,
				Label:          kind == "label",
				Deprecated:     strings.Contains(deprecatedDoc, "Deprecated:"),
				Doc:            deprecatedDoc,
			})
		}
	}

	return fields
}

func hclTag(field *ast.Field) string {
	if field.Tag == nil {
		return ""
	}

	tag, ok := strings.CutPrefix(field.Tag.Value, "`")
	if !ok {
		return ""
	}
	tag, ok = strings.CutSuffix(tag, "`")
	if !ok {
		return ""
	}

	value, ok := reflect.StructTag(tag).Lookup("hcl")
	if !ok {
		return ""
	}

	return value
}

func parseHCLTag(tag string) (name, kind string, optional bool) {
	parts := strings.Split(tag, ",")
	name = parts[0]
	kind = "attribute"

	for _, part := range parts[1:] {
		switch part {
		case "label":
			kind = "label"
		case "block":
			kind = "block"
		case "optional":
			optional = true
		}
	}

	return name, kind, optional
}

func underlyingType(fset *token.FileSet, expr ast.Expr, typeDecls map[string]ast.Expr) string {
	return exprString(fset, resolveType(expr, typeDecls, make(map[string]bool)))
}

func resolveType(expr ast.Expr, typeDecls map[string]ast.Expr, seen map[string]bool) ast.Expr {
	switch t := expr.(type) {
	case *ast.ParenExpr:
		return resolveType(t.X, typeDecls, seen)
	case *ast.StarExpr:
		resolved := resolveType(t.X, typeDecls, seen)
		if isStructExpr(resolved) {
			return ast.NewIdent("struct")
		}
		return resolved
	case *ast.Ident:
		decl, ok := typeDecls[t.Name]
		if !ok || seen[t.Name] {
			return t
		}

		if _, ok := decl.(*ast.StructType); ok {
			return ast.NewIdent("struct")
		}

		seen[t.Name] = true
		defer delete(seen, t.Name)

		return resolveType(decl, typeDecls, seen)
	case *ast.ArrayType:
		return &ast.ArrayType{
			Len: t.Len,
			Elt: resolveType(t.Elt, typeDecls, seen),
		}
	case *ast.MapType:
		return &ast.MapType{
			Key:   t.Key,
			Value: resolveType(t.Value, typeDecls, seen),
		}
	case *ast.InterfaceType:
		return ast.NewIdent("any")
	case *ast.SelectorExpr:
		return t
	case *ast.IndexExpr:
		return t
	case *ast.IndexListExpr:
		return t
	default:
		return expr
	}
}

func isStructExpr(expr ast.Expr) bool {
	ident, ok := expr.(*ast.Ident)
	return ok && ident.Name == "struct"
}

func exprString(fset *token.FileSet, expr ast.Expr) string {
	var buf bytes.Buffer
	if err := printer.Fprint(&buf, fset, expr); err != nil {
		return fmt.Sprintf("%T", expr)
	}
	return buf.String()
}

func docText(doc *ast.CommentGroup) string {
	if doc == nil {
		return ""
	}
	return strings.TrimSpace(doc.Text())
}

func writeManifest(path string, m manifest) error {
	keys := make([]string, 0, len(m.Structs))
	for name := range m.Structs {
		keys = append(keys, name)
	}
	sort.Strings(keys)

	sortedStructs := make(map[string]*manifestStruct, len(m.Structs))
	for _, name := range keys {
		sortedStructs[name] = m.Structs[name]
	}
	m.Structs = sortedStructs

	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(m); err != nil {
		return fmt.Errorf("encode manifest: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		return fmt.Errorf("write manifest: %w", err)
	}

	return nil
}

func warnAboutCheckout(nomadDir string) {
	cmd := exec.Command("git", "-C", nomadDir, "describe", "--tags", "--always", "--dirty")
	out, err := cmd.Output()
	if err != nil {
		return
	}

	description := strings.TrimSpace(string(out))
	if description != nomad.SpecTag {
		fmt.Fprintf(os.Stderr, "specgen: warning: Nomad checkout is at %q, pinned tag is %q\n", description, nomad.SpecTag)
	}
}
