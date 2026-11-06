package lsp

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"
)

const (
	LOKI_NOMAD_FILE_PATH              = "./testdata/loki.nomad.hcl"
	GENERIC_NOMAD_FILE_PATH           = "./testdata/generic.nomad.hcl"
	INVALID_ATTRIBUTE_NOMAD_FILE_PATH = "./testdata/invalid_attribute.nomad.hcl"
	DOCKER_LOGGING_NOMAD_FILE_PATH    = "./testdata/docker_logging.nomad.hcl"
)

func TestServiceBlockHoverInformation(t *testing.T) {
	tests := []struct {
		name           string
		filePath       string
		pos            protocol.Position
		expectedPrefix string
	}{
		{
			name:           "loki nomad file",
			filePath:       LOKI_NOMAD_FILE_PATH,
			pos:            protocol.Position{Line: 28, Character: 5},
			expectedPrefix: "Specifies integrations with Noma",
		},
		{
			name:           "generic nomad file",
			filePath:       GENERIC_NOMAD_FILE_PATH,
			pos:            protocol.Position{Line: 0, Character: 5},
			expectedPrefix: "A less precise block for decla",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := newTestService()
			documentURI := openDocument(t, service, tt.filePath)

			hover, err := service.HandleTextDocumentHover(context.Background(), &protocol.HoverParams{
				TextDocumentPositionParams: protocol.TextDocumentPositionParams{
					TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
					Position:     tt.pos,
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			if hover == nil {
				t.Fatal("expected hover information, got nil")
			}

			if !strings.Contains(hover.Contents.Value, tt.expectedPrefix) {
				t.Errorf("wrong hover information %q, want text containing %q", hover.Contents.Value, tt.expectedPrefix)
			}
		})
	}
}

func TestBlockCompletion(t *testing.T) {
	service := newTestService()
	documentURI := openDocument(t, service, LOKI_NOMAD_FILE_PATH)

	completions, err := service.HandleTextDocumentCompletion(context.Background(), &protocol.CompletionParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
			Position:     protocol.Position{Line: 14, Character: 0},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if completions == nil || len(completions.Items) == 0 {
		t.Fatal("expected completion items, got none")
	}
}

func TestMetaBlockAllowsAnyAttribute(t *testing.T) {
	assertNoErrorDiagnostics(t, GENERIC_NOMAD_FILE_PATH)
}

func TestDockerLoggingConfigBlock(t *testing.T) {
	assertNoErrorDiagnostics(t, DOCKER_LOGGING_NOMAD_FILE_PATH)
}

func TestInvalidAttributeGeneratesDiagnostic(t *testing.T) {
	diags := openDocumentDiagnostics(t, INVALID_ATTRIBUTE_NOMAD_FILE_PATH)

	var found bool
	for _, diag := range diags {
		if diag.Severity != protocol.DiagnosticSeverityError {
			continue
		}
		if strings.Contains(diag.Message, "Unexpected attribute") ||
			strings.Contains(diag.Message, "Unsupported attribute") {
			found = true
			t.Logf("correctly detected invalid attribute: %s", diag.Message)
			break
		}
	}

	if !found {
		t.Errorf("expected an unsupported attribute error, got: %v", diags)
	}
}

func assertNoErrorDiagnostics(t *testing.T, path string) {
	t.Helper()

	for _, diag := range openDocumentDiagnostics(t, path) {
		if diag.Severity == protocol.DiagnosticSeverityError {
			t.Errorf("unexpected diagnostic: %s", diag.Message)
		}
	}
}

func openDocumentDiagnostics(t *testing.T, path string) []protocol.Diagnostic {
	t.Helper()
	return openDocumentWithDiagnostics(t, newTestService(), path)
}

func openDocument(t *testing.T, service *Service, path string) protocol.DocumentURI {
	t.Helper()
	documentURI, _ := openDocumentWithDiagnosticsAndURI(t, service, path)
	return documentURI
}

func openDocumentWithDiagnostics(t *testing.T, service *Service, path string) []protocol.Diagnostic {
	t.Helper()
	_, diags := openDocumentWithDiagnosticsAndURI(t, service, path)
	return diags
}

func openDocumentWithDiagnosticsAndURI(t *testing.T, service *Service, path string) (protocol.DocumentURI, []protocol.Diagnostic) {
	t.Helper()

	absPath, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	documentURI := protocol.DocumentURI(uri.File(absPath))
	diags, err := service.HandleTextDocumentDidOpen(context.Background(), &protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{
			URI:        documentURI,
			LanguageID: "nomad-job",
			Version:    1,
			Text:       string(src),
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

func newTestService() *Service {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(nil, *logger)
}
