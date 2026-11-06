package references

import (
	"testing"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

func addresses(t *testing.T, file *hcl.File) map[string]bool {
	t.Helper()

	got := make(map[string]bool)
	for _, target := range FileReferences(file) {
		got[target.Addr.String()] = true
	}

	return got
}

func parseTestFile(t *testing.T, src string) *hcl.File {
	t.Helper()

	file, diags := hclsyntax.ParseConfig([]byte(src), "test.hcl", hcl.InitialPos)
	if diags.HasErrors() {
		t.Fatalf("parse failed: %s", diags.Error())
	}

	return file
}

func TestCommonBuiltinReferences(t *testing.T) {
	got := make(map[string]bool)
	for _, target := range CommonBuiltinReferences() {
		got[target.Addr.String()] = true
	}

	for _, addr := range []string{
		"node.unique.id",
		"node.datacenter",
		"attr.kernel.name",
		"attr.driver.docker",
		"NOMAD_ALLOC_DIR",
		"NOMAD_TASK_DIR",
		"NOMAD_ALLOC_ID",
		"meta",
	} {
		if !got[addr] {
			t.Errorf("built-in reference %q is missing", addr)
		}
	}
}

func TestFileReferences_MetaBlock(t *testing.T) {
	file := parseTestFile(t, `
job "example" {
  meta {
    owner = "platform"
    team  = "core"
  }
}
`)

	got := addresses(t, file)
	for _, addr := range []string{"meta.owner", "meta.team"} {
		if !got[addr] {
			t.Errorf("meta reference %q is missing: %v", addr, got)
		}
	}
}

func TestFileReferences_MetaObject(t *testing.T) {
	file := parseTestFile(t, `
job "example" {
  meta = {
    owner = "platform"
  }
}
`)

	got := addresses(t, file)
	if !got["meta.owner"] {
		t.Errorf("meta reference %q is missing: %v", "meta.owner", got)
	}
}

func TestFileReferences_NestedMeta(t *testing.T) {
	file := parseTestFile(t, `
job "example" {
  group "cache" {
    meta {
      rack = "r1"
    }
  }
}
`)

	got := addresses(t, file)
	if !got["meta.rack"] {
		t.Errorf("nested meta reference %q is missing: %v", "meta.rack", got)
	}
}

func TestFileReferences_NoMeta(t *testing.T) {
	file := parseTestFile(t, `
job "example" {
  datacenters = ["dc1"]
}
`)

	if got := addresses(t, file); len(got) != 0 {
		t.Errorf("unexpected file references: %v", got)
	}
}
