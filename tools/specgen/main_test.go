package main

import (
	"go/ast"
	"go/token"
	"testing"
)

func TestParseHCLTag(t *testing.T) {
	tests := []struct {
		tag      string
		name     string
		kind     string
		optional bool
	}{
		{tag: "name,label", name: "name", kind: "label"},
		{tag: "region,optional", name: "region", kind: "attribute", optional: true},
		{tag: "constraint,block", name: "constraint", kind: "block"},
		{tag: ",label", name: "", kind: "label"},
		{tag: "attribute", name: "attribute", kind: "attribute"},
	}

	for _, tt := range tests {
		t.Run(tt.tag, func(t *testing.T) {
			name, kind, optional := parseHCLTag(tt.tag)
			if name != tt.name || kind != tt.kind || optional != tt.optional {
				t.Fatalf("parseHCLTag(%q) = (%q, %q, %v), want (%q, %q, %v)",
					tt.tag, name, kind, optional, tt.name, tt.kind, tt.optional)
			}
		})
	}
}

func TestResolveType(t *testing.T) {
	decls := map[string]ast.Expr{
		"ChangeMode": ast.NewIdent("string"),
		"Secrets":    &ast.StructType{Fields: &ast.FieldList{}},
		"Names":      &ast.ArrayType{Elt: ast.NewIdent("string")},
	}
	fset := token.NewFileSet()

	tests := []struct {
		name string
		expr ast.Expr
		want string
	}{
		{name: "named scalar", expr: ast.NewIdent("ChangeMode"), want: "string"},
		{name: "pointer scalar", expr: &ast.StarExpr{X: ast.NewIdent("string")}, want: "string"},
		{name: "named struct", expr: ast.NewIdent("Secrets"), want: "struct"},
		{name: "pointer struct", expr: &ast.StarExpr{X: ast.NewIdent("Secrets")}, want: "struct"},
		{name: "named slice", expr: ast.NewIdent("Names"), want: "[]string"},
		{
			name: "map of slices",
			expr: &ast.MapType{Key: ast.NewIdent("string"), Value: &ast.ArrayType{Elt: ast.NewIdent("string")}},
			want: "map[string][]string",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := underlyingType(fset, tt.expr, decls)
			if got != tt.want {
				t.Fatalf("underlyingType() = %q, want %q", got, tt.want)
			}
		})
	}
}
