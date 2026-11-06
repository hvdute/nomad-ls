package store

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl-lang/reference"
	"github.com/loczek/nomad-ls/internal/languages"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func targetAddresses(targets reference.Targets) []string {
	addresses := make([]string, 0, len(targets))
	for _, target := range targets {
		addresses = append(addresses, target.Addr.String())
	}

	return addresses
}

func containsAll(values []string, want ...string) bool {
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		seen[value] = struct{}{}
	}
	for _, value := range want {
		if _, ok := seen[value]; !ok {
			return false
		}
	}

	return true
}

func TestIndexWorkspace(t *testing.T) {
	dir := t.TempDir()

	writeFile(t, filepath.Join(dir, "job.nomad"), `job "example" {}`)
	writeFile(t, filepath.Join(dir, "nested", "job.nomad.hcl"), `job "nested" {}`)
	writeFile(t, filepath.Join(dir, "prod.vars.hcl"), "dc    = \"dc1\"\ncount = 3\n")
	writeFile(t, filepath.Join(dir, "nested", "nested.vars.hcl"), "zone = \"west\"\n")
	writeFile(t, filepath.Join(dir, "notes.txt"), `not a nomad file`)
	writeFile(t, filepath.Join(dir, ".git", "ignored.vars.hcl"), "dc = \"ignored\"\n")
	writeFile(t, filepath.Join(dir, "node_modules", "ignored.nomad"), `job "ignored" {}`)

	store := NewStore()
	store.SetWorkspaceFolders([]string{dir})

	indexed, err := store.IndexWorkspace()
	if err != nil {
		t.Fatalf("IndexWorkspace: %v", err)
	}
	if indexed != 4 {
		t.Errorf("indexed %d files, want 4", indexed)
	}

	var paths []string
	for _, file := range store.IndexedFiles() {
		paths = append(paths, file.Path)
	}
	want := []string{
		filepath.Join(dir, "job.nomad"),
		filepath.Join(dir, "nested", "job.nomad.hcl"),
		filepath.Join(dir, "nested", "nested.vars.hcl"),
		filepath.Join(dir, "prod.vars.hcl"),
	}
	if len(paths) != len(want) {
		t.Fatalf("indexed files = %v, want %v", paths, want)
	}
	for i, path := range want {
		if paths[i] != path {
			t.Errorf("indexed file %d = %q, want %q", i, paths[i], path)
		}
	}

	targets := targetAddresses(store.VariableTargets(filepath.Join(dir, "job.nomad")))
	if !containsAll(targets, "var.dc", "var.count", "var.zone") {
		t.Errorf("variable targets = %v, want var.dc, var.count and var.zone", targets)
	}
}

func TestIndexFilePrefersOpenDocument(t *testing.T) {
	dir := t.TempDir()
	varFile := filepath.Join(dir, "prod.vars.hcl")
	writeFile(t, varFile, "dc = \"dc1\"\n")

	store := NewStore()
	store.SetWorkspaceFolders([]string{dir})
	if err := store.IndexFile(varFile); err != nil {
		t.Fatal(err)
	}

	document := NewDocument(languages.NomadVariable)
	document.ParseHCL([]byte("dc   = \"dc2\"\nzone = \"west\"\n"), varFile)
	store.AddFile(varFile, document)
	if err := store.IndexFile(varFile); err != nil {
		t.Fatal(err)
	}

	targets := targetAddresses(store.VariableTargets(filepath.Join(dir, "job.nomad")))
	if !containsAll(targets, "var.dc", "var.zone") {
		t.Errorf("variable targets = %v, want var.dc and var.zone", targets)
	}

	// Closing the document must fall back to the file on disk.
	store.RemoveFile(varFile)
	if err := store.IndexFile(varFile); err != nil {
		t.Fatal(err)
	}

	targets = targetAddresses(store.VariableTargets(filepath.Join(dir, "job.nomad")))
	if containsAll(targets, "var.zone") {
		t.Errorf("variable targets still contain the closed document content: %v", targets)
	}
}

func TestIndexFileRemovesMissingFile(t *testing.T) {
	dir := t.TempDir()
	varFile := filepath.Join(dir, "prod.vars.hcl")
	writeFile(t, varFile, "dc = \"dc1\"\n")

	store := NewStore()
	store.SetWorkspaceFolders([]string{dir})
	if err := store.IndexFile(varFile); err != nil {
		t.Fatal(err)
	}
	if len(store.IndexedFiles()) != 1 {
		t.Fatalf("index has %d entries, want 1", len(store.IndexedFiles()))
	}

	if err := os.Remove(varFile); err != nil {
		t.Fatal(err)
	}
	if err := store.IndexFile(varFile); err == nil {
		t.Fatal("IndexFile did not report the missing file")
	}
	if len(store.IndexedFiles()) != 0 {
		t.Errorf("index still has %d entries", len(store.IndexedFiles()))
	}
}

func TestVariableTargetsAreScopedToWorkspaceFolder(t *testing.T) {
	first := t.TempDir()
	second := t.TempDir()

	writeFile(t, filepath.Join(first, "first.vars.hcl"), "dc = \"first\"\n")
	writeFile(t, filepath.Join(second, "second.vars.hcl"), "zone = \"second\"\n")

	store := NewStore()
	store.SetWorkspaceFolders([]string{first, second})
	if _, err := store.IndexWorkspace(); err != nil {
		t.Fatal(err)
	}

	firstTargets := targetAddresses(store.VariableTargets(filepath.Join(first, "job.nomad")))
	if !containsAll(firstTargets, "var.dc") || containsAll(firstTargets, "var.zone") {
		t.Errorf("first folder targets = %v, want only var.dc", firstTargets)
	}

	secondTargets := targetAddresses(store.VariableTargets(filepath.Join(second, "job.nomad")))
	if !containsAll(secondTargets, "var.zone") || containsAll(secondTargets, "var.dc") {
		t.Errorf("second folder targets = %v, want only var.zone", secondTargets)
	}
}

func TestRemoveWorkspaceFolderDropsIndex(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "prod.vars.hcl"), "dc = \"dc1\"\n")

	store := NewStore()
	store.SetWorkspaceFolders([]string{dir})
	if _, err := store.IndexWorkspace(); err != nil {
		t.Fatal(err)
	}
	if len(store.IndexedFiles()) != 1 {
		t.Fatalf("index has %d entries, want 1", len(store.IndexedFiles()))
	}

	store.RemoveWorkspaceFolder(dir)
	if got := len(store.IndexedFiles()); got != 0 {
		t.Errorf("index has %d entries after removing the folder", got)
	}
}

func TestIsVariableFile(t *testing.T) {
	store := NewStore()
	store.SetWorkspaceFolders([]string{"/workspace"})

	tests := []struct {
		path string
		want bool
	}{
		{"/workspace/prod.vars.hcl", true},
		{"/workspace/nested/prod.vars.hcl", true},
		{"/workspace/job.nomad", false},
		{"/workspace/job.nomad.hcl", false},
	}

	for _, tt := range tests {
		if got := store.IsVariableFile(tt.path); got != tt.want {
			t.Errorf("IsVariableFile(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}

	store.SetVariableFilePatterns([]string{"**/*.vars", "*.tfvars"})
	for _, path := range []string{"/workspace/prod.vars", "/workspace/deep/prod.vars", "/workspace/prod.tfvars"} {
		if !store.IsVariableFile(path) {
			t.Errorf("IsVariableFile(%q) = false with the configured patterns", path)
		}
	}
	if store.IsVariableFile("/workspace/prod.vars.hcl") {
		t.Error("IsVariableFile still matches the default pattern after it was replaced")
	}
}

func TestVariableTargetsDescribeDeclarations(t *testing.T) {
	dir := t.TempDir()
	varFile := filepath.Join(dir, "prod.vars.hcl")
	writeFile(t, varFile, "dc = \"dc1\"\n")

	store := NewStore()
	store.SetWorkspaceFolders([]string{dir})
	if err := store.IndexFile(varFile); err != nil {
		t.Fatal(err)
	}

	targets := store.VariableTargets(filepath.Join(dir, "job.nomad"))
	if len(targets) != 1 {
		t.Fatalf("got %d targets, want 1", len(targets))
	}
	target := targets[0]
	if target.Name != "dc" {
		t.Errorf("target name = %q, want dc", target.Name)
	}
	if target.RangePtr == nil || target.RangePtr.Filename != varFile {
		t.Errorf("target range = %+v, want a range in %q", target.RangePtr, varFile)
	}
	if target.Description.Value == "" {
		t.Error("target has no description")
	}
	if !target.Addr.Equals(lang.Address{lang.RootStep{Name: "var"}, lang.AttrStep{Name: "dc"}}) {
		t.Errorf("target address = %v, want var.dc", target.Addr)
	}
}
