package lsp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"

	"github.com/loczek/nomad-ls/internal/lsp/testserver"
)

var updateGolden = flag.Bool("update", false, "update golden files")

const protocolSource = `variables {
  dc = "dc1"
}

job "example" {
  datacenters = [var.dc]

  group "g" {
    task "t" {
      driver = "exec"

      config {
        command = "echo"
      }
    }
  }
}
`

func TestInitializeCapabilitiesGolden(t *testing.T) {
	server := testserver.Start(t)

	result, err := server.Initialize(context.Background(), clientCapabilities())
	if err != nil {
		t.Fatal(err)
	}

	got, err := json.MarshalIndent(result.Capabilities, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')

	golden := filepath.Join("testdata", "capabilities.golden")
	if *updateGolden {
		if err := os.WriteFile(golden, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}

	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("read golden file: %v (run go test ./internal/lsp -run TestInitializeCapabilitiesGolden -update)", err)
	}

	if !bytes.Equal(got, want) {
		t.Fatalf("capabilities changed:\n got: %s\nwant: %s\n(run with -update to accept)",
			got, want)
	}
}

func TestProtocolLifecycle(t *testing.T) {
	ctx := context.Background()
	server := testserver.Start(t)

	if _, err := server.Initialize(ctx, clientCapabilitiesWithoutPull()); err != nil {
		t.Fatal(err)
	}

	documentURI := protocol.DocumentURI(uri.File(filepath.Join(t.TempDir(), "lifecycle.nomad")))
	if err := server.DidOpen(ctx, documentURI, "nomad-job", protocolSource); err != nil {
		t.Fatal(err)
	}

	openDiagnostics, ok := server.NextDiagnostics(2 * time.Second)
	if !ok {
		t.Fatal("no diagnostics after didOpen")
	}
	if openDiagnostics.URI != documentURI {
		t.Fatalf("diagnostics for %q, want %q", openDiagnostics.URI, documentURI)
	}

	var hover protocol.Hover
	if err := server.Call(ctx, protocol.MethodTextDocumentHover, protocol.HoverParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
			Position:     protocol.Position{Line: 4, Character: 4},
		},
	}, &hover); err != nil {
		t.Fatal(err)
	}
	if hover.Contents.Value == "" {
		t.Fatal("hover returned no content")
	}

	var completions protocol.CompletionList
	if err := server.Call(ctx, protocol.MethodTextDocumentCompletion, protocol.CompletionParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
			Position:     protocol.Position{Line: 7, Character: 2},
		},
	}, &completions); err != nil {
		t.Fatal(err)
	}
	if len(completions.Items) == 0 {
		t.Fatal("completion returned no items")
	}

	if err := server.DidChange(ctx, documentURI, 2, protocolSource+"\n"); err != nil {
		t.Fatal(err)
	}
	changeDiagnostics, ok := server.NextDiagnostics(2 * time.Second)
	if !ok {
		t.Fatal("no diagnostics after didChange")
	}
	if changeDiagnostics.Version != 2 {
		t.Fatalf("diagnostics version = %d, want 2", changeDiagnostics.Version)
	}

	if err := server.DidSave(ctx, documentURI, protocolSource); err != nil {
		t.Fatal(err)
	}
	if _, ok := server.NextDiagnostics(2 * time.Second); !ok {
		t.Fatal("no diagnostics after didSave")
	}

	if err := server.DidClose(ctx, documentURI); err != nil {
		t.Fatal(err)
	}
	closeDiagnostics, ok := server.NextDiagnostics(2 * time.Second)
	if !ok {
		t.Fatal("no diagnostics after didClose")
	}
	if len(closeDiagnostics.Diagnostics) != 0 {
		t.Fatalf("diagnostics were not cleared on close: %v", closeDiagnostics.Diagnostics)
	}

	if err := server.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	if err := server.Exit(ctx); err != nil {
		t.Fatal(err)
	}
	if !server.WaitForExit(2 * time.Second) {
		t.Fatal("server did not exit")
	}
	if code := server.ExitCode(); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
}

func TestProtocolRegistersFileWatchers(t *testing.T) {
	ctx := context.Background()
	server := testserver.Start(t)

	if _, err := server.Initialize(ctx, clientCapabilities()); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		for _, notification := range server.Notifications() {
			if notification.Method == protocol.MethodClientRegisterCapability {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}

	t.Fatalf("no file watcher registration: %v", server.Notifications())
}

func TestProtocolUnknownNotificationDoesNotDisconnect(t *testing.T) {
	ctx := context.Background()
	server := testserver.Start(t)

	if _, err := server.Initialize(ctx, clientCapabilities()); err != nil {
		t.Fatal(err)
	}

	if err := server.Notify(ctx, "$/unknownNotification", nil); err != nil {
		t.Fatal(err)
	}

	documentURI := protocol.DocumentURI(uri.File(filepath.Join(t.TempDir(), "unknown.nomad")))
	if err := server.DidOpen(ctx, documentURI, "nomad-job", protocolSource); err != nil {
		t.Fatal(err)
	}

	var hover protocol.Hover
	if err := server.Call(ctx, protocol.MethodTextDocumentHover, protocol.HoverParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
			Position:     protocol.Position{Line: 4, Character: 4},
		},
	}, &hover); err != nil {
		t.Fatalf("request after an unknown notification failed: %v", err)
	}
}

func TestProtocolUnknownRequestReturnsError(t *testing.T) {
	ctx := context.Background()
	server := testserver.Start(t)

	if _, err := server.Initialize(ctx, clientCapabilities()); err != nil {
		t.Fatal(err)
	}

	if err := server.Call(ctx, "$/unknownRequest", nil, nil); err == nil {
		t.Fatal("unknown request did not return an error")
	}
}

func TestProtocolPullDiagnosticsFlow(t *testing.T) {
	ctx := context.Background()
	server := testserver.Start(t)

	if _, err := server.Initialize(ctx, clientCapabilities()); err != nil {
		t.Fatal(err)
	}

	documentURI := protocol.DocumentURI(uri.File(filepath.Join(t.TempDir(), "pull.nomad")))
	if err := server.DidOpen(ctx, documentURI, "nomad-job", protocolSource+"\nunknown = true\n"); err != nil {
		t.Fatal(err)
	}

	// Pull clients do not receive push diagnostics.
	if _, ok := server.NextDiagnostics(200 * time.Millisecond); ok {
		t.Fatal("pull client received push diagnostics")
	}

	var full map[string]interface{}
	if err := server.Call(ctx, "textDocument/diagnostic", map[string]interface{}{
		"textDocument": map[string]interface{}{"uri": documentURI},
	}, &full); err != nil {
		t.Fatal(err)
	}
	if full["kind"] != "full" {
		t.Fatalf("report kind = %v, want full", full["kind"])
	}

	resultID, ok := full["resultId"].(string)
	if !ok || resultID == "" {
		t.Fatalf("report has no result id: %v", full)
	}

	var unchanged map[string]interface{}
	if err := server.Call(ctx, "textDocument/diagnostic", map[string]interface{}{
		"textDocument":     map[string]interface{}{"uri": documentURI},
		"previousResultId": resultID,
	}, &unchanged); err != nil {
		t.Fatal(err)
	}
	if unchanged["kind"] != "unchanged" {
		t.Fatalf("report kind = %v, want unchanged", unchanged["kind"])
	}
}

func TestAdvertisedCapabilitiesRespond(t *testing.T) {
	ctx := context.Background()
	server := testserver.Start(t)

	result, err := server.Initialize(ctx, clientCapabilities())
	if err != nil {
		t.Fatal(err)
	}

	documentURI := protocol.DocumentURI(uri.File(filepath.Join(t.TempDir(), "capabilities.nomad")))
	if err := server.DidOpen(ctx, documentURI, "nomad-job", protocolSource+"\nunknown = true\n"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)

	position := protocol.TextDocumentPositionParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
		Position:     protocol.Position{Line: 7, Character: 2},
	}
	varReferencePosition := protocol.TextDocumentPositionParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
		Position:     protocol.Position{Line: 5, Character: 20},
	}

	requests := []struct {
		name   string
		method string
		params interface{}
	}{
		{"hover", protocol.MethodTextDocumentHover, protocol.HoverParams{TextDocumentPositionParams: position}},
		{"signatureHelp", protocol.MethodTextDocumentSignatureHelp, protocol.SignatureHelpParams{TextDocumentPositionParams: position}},
		{"completion", protocol.MethodTextDocumentCompletion, protocol.CompletionParams{TextDocumentPositionParams: position}},
		{"completionResolve", protocol.MethodCompletionItemResolve, protocol.CompletionItem{Label: "datacenters"}},
		{"definition", protocol.MethodTextDocumentDefinition, protocol.DefinitionParams{TextDocumentPositionParams: varReferencePosition}},
		{"references", protocol.MethodTextDocumentReferences, protocol.ReferenceParams{
			TextDocumentPositionParams: varReferencePosition,
			Context:                    protocol.ReferenceContext{IncludeDeclaration: true},
		}},
		{"prepareRename", protocol.MethodTextDocumentPrepareRename, protocol.PrepareRenameParams{TextDocumentPositionParams: varReferencePosition}},
		{"rename", protocol.MethodTextDocumentRename, protocol.RenameParams{
			TextDocumentPositionParams: varReferencePosition,
			NewName:                    "datacenter",
		}},
		{"codeAction", protocol.MethodTextDocumentCodeAction, protocol.CodeActionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
			Range:        protocol.Range{Start: protocol.Position{Line: 13, Character: 0}, End: protocol.Position{Line: 13, Character: 15}},
		}},
		{"codeLens", protocol.MethodTextDocumentCodeLens, protocol.CodeLensParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
		}},
		{"documentLink", protocol.MethodTextDocumentDocumentLink, protocol.DocumentLinkParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
		}},
		{"documentSymbol", protocol.MethodTextDocumentDocumentSymbol, protocol.DocumentSymbolParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
		}},
		{"foldingRange", protocol.MethodTextDocumentFoldingRange, protocol.FoldingRangeParams{
			TextDocumentPositionParams: position,
		}},
		{"formatting", protocol.MethodTextDocumentFormatting, protocol.DocumentFormattingParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
			Options:      protocol.FormattingOptions{InsertSpaces: true, TabSize: 2},
		}},
		{"rangeFormatting", protocol.MethodTextDocumentRangeFormatting, protocol.DocumentRangeFormattingParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
			Range:        protocol.Range{Start: protocol.Position{Line: 0, Character: 0}, End: protocol.Position{Line: 3, Character: 0}},
			Options:      protocol.FormattingOptions{InsertSpaces: true, TabSize: 2},
		}},
		{"onTypeFormatting", protocol.MethodTextDocumentOnTypeFormatting, protocol.DocumentOnTypeFormattingParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
			Position:     protocol.Position{Line: 13, Character: 0},
			Ch:           "}",
		}},
		{"selectionRange", "textDocument/selectionRange", protocol.SelectionRangeParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
			Positions:    []protocol.Position{position.Position},
		}},
		{"inlayHint", "textDocument/inlayHint", map[string]interface{}{
			"textDocument": map[string]interface{}{"uri": documentURI},
			"range": map[string]interface{}{
				"start": map[string]interface{}{"line": 0, "character": 0},
				"end":   map[string]interface{}{"line": 13, "character": 0},
			},
		}},
		{"semanticTokens", "textDocument/semanticTokens/full", protocol.SemanticTokensParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
		}},
		{"executeCommand", protocol.MethodWorkspaceExecuteCommand, protocol.ExecuteCommandParams{
			Command:   "nomad-ls.openDocumentation",
			Arguments: []interface{}{"https://developer.hashicorp.com/nomad/docs"},
		}},
	}

	// Every request that is advertised must be handled without an error.
	if result.Capabilities.DocumentFormattingProvider == nil {
		t.Fatal("formatting is not advertised")
	}

	for _, request := range requests {
		t.Run(request.name, func(t *testing.T) {
			var result interface{}
			if err := server.Call(ctx, request.method, request.params, &result); err != nil {
				t.Fatalf("%s returned an error: %v", request.method, err)
			}
		})
	}
}

func clientCapabilities() map[string]interface{} {
	return map[string]interface{}{
		"general": map[string]interface{}{
			"positionEncodings": []string{"utf-8", "utf-16"},
		},
		"textDocument": map[string]interface{}{
			"completion": map[string]interface{}{
				"completionItem": map[string]interface{}{
					"snippetSupport": true,
					"resolveSupport": map[string]interface{}{
						"properties": []string{"documentation", "detail"},
					},
				},
			},
			"documentSymbol": map[string]interface{}{
				"hierarchicalDocumentSymbolSupport": true,
			},
			"semanticTokens": map[string]interface{}{},
			"documentLink":   map[string]interface{}{},
			"codeLens":       map[string]interface{}{},
			"rename":         map[string]interface{}{"prepareSupport": true},
			"codeAction": map[string]interface{}{
				"codeActionLiteralSupport": map[string]interface{}{
					"codeActionKind": map[string]interface{}{
						"valueSet": []string{"quickfix", "source"},
					},
				},
			},
			"diagnostic": map[string]interface{}{},
			"inlayHint":  map[string]interface{}{},
		},
		"workspace": map[string]interface{}{
			"workspaceFolders":      true,
			"configuration":         true,
			"didChangeWatchedFiles": map[string]interface{}{},
		},
	}
}

func TestProtocolPullsConfiguration(t *testing.T) {
	ctx := context.Background()
	server := testserver.Start(t)

	server.SetRequestHandler(protocol.MethodWorkspaceConfiguration, func(params json.RawMessage) (interface{}, error) {
		return []map[string]interface{}{{
			"validation": map[string]interface{}{"references": false},
		}}, nil
	})

	if _, err := server.Initialize(ctx, clientCapabilitiesWithoutPull()); err != nil {
		t.Fatal(err)
	}

	documentURI := protocol.DocumentURI(uri.File(filepath.Join(t.TempDir(), "pulled.nomad")))
	if err := server.DidOpen(ctx, documentURI, "nomad-job", "job \"example\" {\n  datacenters = [var.zone]\n}\n"); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		for _, diagnostics := range server.Diagnostics() {
			if diagnostics.URI == documentURI && !diagnosticsContain(diagnostics.Diagnostics, "No declaration found") {
				goto pulled
			}
		}
		time.Sleep(10 * time.Millisecond)
	}

	t.Fatalf("the pulled settings did not disable reference validation: %v", server.Diagnostics())

pulled:
	sawConfigurationRequest := false
	for _, notification := range server.Notifications() {
		if notification.Method == protocol.MethodWorkspaceConfiguration {
			sawConfigurationRequest = true
		}
	}
	if !sawConfigurationRequest {
		t.Fatal("the server did not request its configuration from the client")
	}
}

func diagnosticsContain(diagnostics []protocol.Diagnostic, substring string) bool {
	for _, diagnostic := range diagnostics {
		if strings.Contains(diagnostic.Message, substring) {
			return true
		}
	}

	return false
}

func TestProtocolUnsupportedFilePublishesWarning(t *testing.T) {
	ctx := context.Background()
	server := testserver.Start(t)

	if _, err := server.Initialize(ctx, clientCapabilitiesWithoutPull()); err != nil {
		t.Fatal(err)
	}

	unsupportedURI := protocol.DocumentURI(uri.File(filepath.Join(t.TempDir(), "notes.txt")))
	if err := server.DidOpen(ctx, unsupportedURI, "plaintext", "just some notes"); err != nil {
		t.Fatal(err)
	}

	diagnostics, ok := server.NextDiagnostics(2 * time.Second)
	if !ok {
		t.Fatal("no diagnostics for the unsupported file")
	}
	if len(diagnostics.Diagnostics) != 1 {
		t.Fatalf("got %d diagnostics, want 1: %v", len(diagnostics.Diagnostics), diagnostics.Diagnostics)
	}
	if !strings.Contains(diagnostics.Diagnostics[0].Message, "unsupported file kind") {
		t.Errorf("message %q does not mention the unsupported file kind", diagnostics.Diagnostics[0].Message)
	}

	// An unsupported notification must not close the connection.
	jobURI := protocol.DocumentURI(uri.File(filepath.Join(t.TempDir(), "job.nomad")))
	if err := server.DidOpen(ctx, jobURI, "nomad-job", protocolSource); err != nil {
		t.Fatal(err)
	}

	var hover protocol.Hover
	if err := server.Call(ctx, protocol.MethodTextDocumentHover, protocol.HoverParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: jobURI},
			Position:     protocol.Position{Line: 4, Character: 4},
		},
	}, &hover); err != nil {
		t.Fatalf("request after an unsupported file failed: %v", err)
	}
}

// clientCapabilitiesWithoutPull leaves out pull diagnostics so that push
// diagnostics are published during the lifecycle test.
func clientCapabilitiesWithoutPull() map[string]interface{} {
	capabilities := clientCapabilities()
	textDocument := capabilities["textDocument"].(map[string]interface{})
	delete(textDocument, "diagnostic")

	return capabilities
}
