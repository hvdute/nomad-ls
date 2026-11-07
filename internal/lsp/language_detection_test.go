package lsp

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"

	"github.com/loczek/nomad-ls/internal/languages"
)

// openDetectedDocument opens a document with an explicit language identifier
// and returns its diagnostics.
func openDetectedDocument(t *testing.T, service *Service, filename, languageID, content string) (protocol.DocumentURI, []protocol.Diagnostic) {
	t.Helper()

	documentURI := protocol.DocumentURI(uri.File(filepath.Join(t.TempDir(), filename)))
	diags, err := service.HandleTextDocumentDidOpen(context.Background(), &protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{
			URI:        documentURI,
			LanguageID: protocol.LanguageIdentifier(languageID),
			Version:    1,
			Text:       content,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if diags == nil {
		return documentURI, nil
	}

	return documentURI, *diags
}

// requireDocumentLanguage fails unless the stored document has the given
// language.
func requireDocumentLanguage(t *testing.T, service *Service, documentURI protocol.DocumentURI, want languages.LanguageID) {
	t.Helper()

	file, err := service.store.GetFile(documentURI.Filename())
	if err != nil {
		t.Fatalf("document was not stored: %v", err)
	}
	if got := file.LanguageID(); got != want {
		t.Errorf("document language = %q, want %q", got, want)
	}
}

func TestDidOpenDetectsAgentFromContent(t *testing.T) {
	service := newTestService()
	documentURI, diags := openDetectedDocument(t, service, "agent.hcl", "hcl", `
data_dir = "/opt/nomad"

client {
  enabled = true
}
`)

	requireNoErrorDiagnostics(t, diags)
	requireDocumentLanguage(t, service, documentURI, languages.NomadAgent)
}

func TestDidOpenDetectsVolumeFromSuffix(t *testing.T) {
	service := newTestService()
	documentURI, diags := openDetectedDocument(t, service, "volume.nomad.csi", "hcl", `
id          = "volume-id"
name        = "volume-name"
type        = "csi"
plugin_id   = "plugin-id"
external_id = "external-id"
snapshot_id = "snapshot-id"

capability {
  access_mode     = "single-node-writer"
  attachment_mode = "file-system"
}

mount_options {}
`)

	requireNoErrorDiagnostics(t, diags)
	requireDocumentLanguage(t, service, documentURI, languages.NomadCSIVolume)
}

func TestDidOpenVariableFileIsNotAJob(t *testing.T) {
	service := newTestService()
	documentURI, diags := openDetectedDocument(t, service, "example.nomad.var", "hcl", `
path = "nomad/jobs/example"

items {
  key = "value"
}
`)

	requireNoErrorDiagnostics(t, diags)
	requireDocumentLanguage(t, service, documentURI, languages.NomadVariable)
}

func TestDidOpenJobVarsFileIsNotAJob(t *testing.T) {
	service := newTestService()
	documentURI, diags := openDetectedDocument(t, service, "example.vars.hcl", "hcl", `
dc     = "dc1"
region = "global"
`)

	requireNoErrorDiagnostics(t, diags)
	requireDocumentLanguage(t, service, documentURI, languages.NomadJobVars)
}

func TestDidOpenLanguageIDWins(t *testing.T) {
	service := newTestService()
	documentURI, _ := openDetectedDocument(t, service, "job.nomad", "nomad-acl", "namespace \"default\" {\n  policy = \"read\"\n}\n")

	requireDocumentLanguage(t, service, documentURI, languages.NomadACL)
}

func TestDidOpenUnsupportedFilePublishesWarning(t *testing.T) {
	service := newTestService()
	documentURI, diags := openDetectedDocument(t, service, "notes.txt", "plaintext", "just some notes")

	if len(diags) != 1 {
		t.Fatalf("got %d diagnostics, want 1: %v", len(diags), diags)
	}
	if diags[0].Severity != protocol.DiagnosticSeverityWarning {
		t.Errorf("severity = %v, want warning", diags[0].Severity)
	}
	if !strings.Contains(diags[0].Message, "unsupported file kind") {
		t.Errorf("message %q does not mention the unsupported file kind", diags[0].Message)
	}
	if service.store.Contains(documentURI.Filename()) {
		t.Error("unsupported document was stored")
	}
}

func TestDidOpenUnsupportedFileGetsNoJobDiagnostics(t *testing.T) {
	service := newTestService()
	_, diags := openDetectedDocument(t, service, "agent.hcl", "hcl", "definitely not hcl = ")

	if len(diags) == 0 {
		t.Skip("the parser accepted the document")
	}
	for _, diag := range diags {
		if strings.Contains(diag.Message, "Unsupported argument") || strings.Contains(diag.Message, "Unsupported block") {
			t.Errorf("unsupported file received job schema diagnostics: %s", diag.Message)
		}
	}
}
