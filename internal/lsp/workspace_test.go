package lsp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.lsp.dev/jsonrpc2"
	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"

	"github.com/loczek/nomad-ls/internal/languages"
)

const workspaceJobSource = `job "example" {
  datacenters = [var.zone]
}
`

func writeWorkspaceFile(t *testing.T, dir, name, content string) string {
	t.Helper()

	filePath := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(filePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filePath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	return filePath
}

func newWorkspaceService(t *testing.T, folders ...string) *Service {
	t.Helper()

	service := newTestService()
	service.configureWorkspace(rawInitializeParams{
		WorkspaceFolders: workspaceFolders(folders...),
	}, settings{})

	return service
}

func workspaceFolders(folders ...string) []protocol.WorkspaceFolder {
	result := make([]protocol.WorkspaceFolder, 0, len(folders))
	for _, folder := range folders {
		result = append(result, protocol.WorkspaceFolder{
			URI:  string(uri.File(folder)),
			Name: filepath.Base(folder),
		})
	}

	return result
}

func requireDiagnosticAbsent(t *testing.T, diags []protocol.Diagnostic, substring string) {
	t.Helper()

	for _, diag := range diags {
		if strings.Contains(diag.Message, substring) {
			t.Fatalf("unexpected diagnostic %q contains %q", diag.Message, substring)
		}
	}
}

func TestWorkspaceFolderPaths(t *testing.T) {
	dir := t.TempDir()

	tests := []struct {
		name string
		raw  rawInitializeParams
		want []string
	}{
		{
			name: "workspace folders",
			raw: rawInitializeParams{
				WorkspaceFolders: workspaceFolders(dir),
			},
			want: []string{dir},
		},
		{
			name: "root uri",
			raw: rawInitializeParams{
				RootURI: documentURIPtr(dir),
			},
			want: []string{dir},
		},
		{
			name: "root path",
			raw: rawInitializeParams{
				RootPath: dir,
			},
			want: []string{dir},
		},
		{
			name: "workspace folders win over root uri",
			raw: rawInitializeParams{
				WorkspaceFolders: workspaceFolders(dir),
				RootURI:          documentURIPtr(t.TempDir()),
			},
			want: []string{dir},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := workspaceFolderPaths(tt.raw)
			if len(got) != len(tt.want) {
				t.Fatalf("paths = %v, want %v", got, tt.want)
			}
			for i, want := range tt.want {
				if got[i] != want {
					t.Errorf("path %d = %q, want %q", i, got[i], want)
				}
			}
		})
	}
}

func documentURIPtr(path string) *protocol.DocumentURI {
	documentURI := protocol.DocumentURI(uri.File(path))

	return &documentURI
}

func TestIndexedVariableFileDeclaresJobVariable(t *testing.T) {
	dir := t.TempDir()
	jobPath := writeWorkspaceFile(t, dir, "main.nomad", workspaceJobSource)
	varsPath := writeWorkspaceFile(t, dir, "prod.vars.hcl", "zone = \"west\"\n")

	service := newTestService()
	_, diags := openDocumentWithDiagnosticsAndURI(t, service, jobPath)
	requireDiagnosticContaining(t, diags, "No declaration found")

	service.configureWorkspace(rawInitializeParams{
		WorkspaceFolders: workspaceFolders(dir),
	}, settings{})
	if _, err := service.store.IndexWorkspace(); err != nil {
		t.Fatal(err)
	}

	file, err := service.store.GetFile(jobPath)
	if err != nil {
		t.Fatal(err)
	}
	diags, err = service.validateDocument(context.Background(), jobPath, file, nil)
	if err != nil {
		t.Fatalf("validateDocument: %v", err)
	}
	requireDiagnosticAbsent(t, diags, "No declaration found")

	// The variable target points at the declaring file.
	targets := service.store.VariableTargets(jobPath)
	if len(targets) != 1 {
		t.Fatalf("got %d variable targets, want 1", len(targets))
	}
	if targets[0].RangePtr == nil || targets[0].RangePtr.Filename != varsPath {
		t.Errorf("target range = %+v, want a range in %q", targets[0].RangePtr, varsPath)
	}

	if got := file.LanguageID(); got != languages.NomadJob {
		t.Errorf("job language = %q, want %q", got, languages.NomadJob)
	}
}

func TestWatchedVariableFileRefreshesJobDiagnostics(t *testing.T) {
	dir := t.TempDir()
	jobPath := writeWorkspaceFile(t, dir, "main.nomad", workspaceJobSource)
	varsPath := writeWorkspaceFile(t, dir, "prod.vars.hcl", "dc = \"dc1\"\n")

	recorder := &notificationRecorder{}
	service := New(recorder, discardLogger())
	service.configureWorkspace(rawInitializeParams{
		WorkspaceFolders: workspaceFolders(dir),
	}, settings{})
	if _, err := service.store.IndexWorkspace(); err != nil {
		t.Fatal(err)
	}

	documentURI, diags := openDocumentWithDiagnosticsAndURI(t, service, jobPath)
	requireDiagnosticContaining(t, diags, "No declaration found")

	// The variable file now declares the missing variable.
	writeWorkspaceFile(t, dir, "prod.vars.hcl", "zone = \"west\"\n")

	req, err := jsonrpc2.NewNotification(protocol.MethodWorkspaceDidChangeWatchedFiles, protocol.DidChangeWatchedFilesParams{
		Changes: []*protocol.FileEvent{{
			Type: protocol.FileChangeTypeChanged,
			URI:  uri.File(varsPath),
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Handle(context.Background(), nil, req); err != nil {
		t.Fatalf("handle watched files: %v", err)
	}

	notifications := recorder.diagnosticsNotifications()
	if len(notifications) == 0 {
		t.Fatal("no diagnostics were published after the variable file changed")
	}
	last := notifications[len(notifications)-1]
	if last.URI != documentURI {
		t.Fatalf("diagnostics for %q, want %q", last.URI, documentURI)
	}
	requireDiagnosticAbsent(t, last.Diagnostics, "No declaration found")
}

func TestVariableFileEditRefreshesJobDiagnostics(t *testing.T) {
	dir := t.TempDir()
	jobPath := writeWorkspaceFile(t, dir, "main.nomad", workspaceJobSource)
	varsPath := writeWorkspaceFile(t, dir, "prod.vars.hcl", "dc = \"dc1\"\n")

	recorder := &notificationRecorder{}
	service := New(recorder, discardLogger())
	service.configureWorkspace(rawInitializeParams{
		WorkspaceFolders: workspaceFolders(dir),
	}, settings{})
	if _, err := service.store.IndexWorkspace(); err != nil {
		t.Fatal(err)
	}

	documentURI, diags := openDocumentWithDiagnosticsAndURI(t, service, jobPath)
	requireDiagnosticContaining(t, diags, "No declaration found")

	openVariableFile(t, service, varsPath, "dc = \"dc1\"\n")
	if _, err := service.HandleTextDocumentDidChange(context.Background(), &protocol.DidChangeTextDocumentParams{
		TextDocument: protocol.VersionedTextDocumentIdentifier{
			TextDocumentIdentifier: protocol.TextDocumentIdentifier{URI: protocol.DocumentURI(uri.File(varsPath))},
			Version:                2,
		},
		ContentChanges: []protocol.TextDocumentContentChangeEvent{{Text: "zone = \"west\"\n"}},
	}); err != nil {
		t.Fatalf("didChange: %v", err)
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		notifications := recorder.diagnosticsNotifications()
		for i := len(notifications) - 1; i >= 0; i-- {
			if notifications[i].URI != documentURI {
				continue
			}
			if !hasDiagnosticContaining(notifications[i].Diagnostics, "No declaration found") {
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}

	t.Fatalf("job diagnostics were not refreshed: %v", recorder.diagnosticsNotifications())
}

func hasDiagnosticContaining(diags []protocol.Diagnostic, substring string) bool {
	for _, diag := range diags {
		if strings.Contains(diag.Message, substring) {
			return true
		}
	}

	return false
}

func openVariableFile(t *testing.T, service *Service, filePath, content string) {
	t.Helper()

	if _, err := service.HandleTextDocumentDidOpen(context.Background(), &protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{
			URI:        protocol.DocumentURI(uri.File(filePath)),
			LanguageID: "hcl",
			Version:    1,
			Text:       content,
		},
	}); err != nil {
		t.Fatal(err)
	}
}

func TestHandleDidChangeWorkspaceFolders(t *testing.T) {
	first := t.TempDir()
	second := t.TempDir()

	writeWorkspaceFile(t, first, "first.vars.hcl", "dc = \"first\"\n")
	writeWorkspaceFile(t, second, "second.vars.hcl", "zone = \"second\"\n")

	service := newWorkspaceService(t, first)
	if _, err := service.store.IndexWorkspace(); err != nil {
		t.Fatal(err)
	}
	if got := len(service.store.IndexedFiles()); got != 1 {
		t.Fatalf("indexed files = %d, want 1", got)
	}

	service.Handle(context.Background(), nil, mustNotification(t, protocol.MethodWorkspaceDidChangeWorkspaceFolders, protocol.DidChangeWorkspaceFoldersParams{
		Event: protocol.WorkspaceFoldersChangeEvent{
			Added: workspaceFolders(second),
		},
	}))
	if got := len(service.store.IndexedFiles()); got != 2 {
		t.Fatalf("indexed files after adding a folder = %d, want 2", got)
	}

	service.Handle(context.Background(), nil, mustNotification(t, protocol.MethodWorkspaceDidChangeWorkspaceFolders, protocol.DidChangeWorkspaceFoldersParams{
		Event: protocol.WorkspaceFoldersChangeEvent{
			Removed: workspaceFolders(first),
		},
	}))

	files := service.store.IndexedFiles()
	if len(files) != 1 {
		t.Fatalf("indexed files after removing a folder = %d, want 1", len(files))
	}
	if files[0].Path != filepath.Join(second, "second.vars.hcl") {
		t.Errorf("remaining indexed file = %q", files[0].Path)
	}
}

func mustNotification(t *testing.T, method string, params interface{}) jsonrpc2.Request {
	t.Helper()

	req, err := jsonrpc2.NewNotification(method, params)
	if err != nil {
		t.Fatal(err)
	}

	return req
}
