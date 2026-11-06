package lsp

import (
	"context"
	"path/filepath"
	"testing"

	"go.lsp.dev/jsonrpc2"
	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"
)

func TestPullDiagnosticsCapability(t *testing.T) {
	service := newTestService()
	initializeWithDiagnostics(t, service, true, "")

	result, err := service.HandleInitialize(context.Background(), &protocol.InitializedParams{})
	if err != nil {
		t.Fatal(err)
	}

	options := result.Capabilities.DiagnosticProvider
	if options == nil {
		t.Fatal("pull diagnostics are not advertised to a capable client")
	}
	if options.InterFileDependencies || options.WorkspaceDiagnostics {
		t.Errorf("unexpected dependency options: %+v", options)
	}
}

func TestPullDiagnosticsDisabledWithoutClientSupport(t *testing.T) {
	service := newTestService()
	initializeWithDiagnostics(t, service, false, "")

	result, err := service.HandleInitialize(context.Background(), &protocol.InitializedParams{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Capabilities.DiagnosticProvider != nil {
		t.Fatal("pull diagnostics are advertised to a client without support")
	}
}

func TestPushModeDisablesPullDiagnostics(t *testing.T) {
	service := newTestService()
	initializeWithDiagnostics(t, service, true, diagnosticsModePush)

	result, err := service.HandleInitialize(context.Background(), &protocol.InitializedParams{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Capabilities.DiagnosticProvider != nil {
		t.Fatal("pull diagnostics are advertised in push mode")
	}
}

func TestPullDiagnosticsSuppressPushNotifications(t *testing.T) {
	recorder := &notificationRecorder{}
	service := New(recorder, discardLogger())
	initializeWithDiagnostics(t, service, true, "")

	sendDidOpen(t, service, "job \"example\" {\n  unknown = true\n}\n")

	if publishes := recorder.diagnosticsNotifications(); len(publishes) != 0 {
		t.Fatalf("pull client received push diagnostics: %v", publishes)
	}

	var refreshes int
	for _, notification := range recorder.notificationsOfType(methodWorkspaceDiagnosticRefresh) {
		if notification.method == methodWorkspaceDiagnosticRefresh {
			refreshes++
		}
	}
	if refreshes == 0 {
		t.Fatal("pull client did not receive a diagnostic refresh")
	}
}

func TestPullDiagnosticsReport(t *testing.T) {
	service := newTestService()
	initializeWithDiagnostics(t, service, true, "")

	src := "job \"example\" {\n  datacenters = [\"dc1\"]\n  unknown     = true\n}\n"
	documentURI := sendDidOpen(t, service, src)

	report, err := service.HandleTextDocumentDiagnostic(context.Background(), &documentDiagnosticParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
	})
	if err != nil {
		t.Fatal(err)
	}

	full, ok := report.(fullDocumentDiagnosticReport)
	if !ok {
		t.Fatalf("report is %T, want a full report", report)
	}
	if full.Kind != "full" {
		t.Errorf("kind = %q, want full", full.Kind)
	}
	if full.ResultID != "1" {
		t.Errorf("result id = %q, want the document version", full.ResultID)
	}

	var foundCode bool
	for _, diag := range full.Items {
		if diag.Code == "schema/unexpected-attribute" {
			foundCode = true
		}
	}
	if !foundCode {
		t.Fatalf("report does not include the unexpected attribute: %v", full.Items)
	}
}

func TestPullDiagnosticsUnchanged(t *testing.T) {
	service := newTestService()
	initializeWithDiagnostics(t, service, true, "")

	documentURI := sendDidOpen(t, service, "job \"example\" {\n  unknown = true\n}\n")

	report, err := service.HandleTextDocumentDiagnostic(context.Background(), &documentDiagnosticParams{
		TextDocument:     protocol.TextDocumentIdentifier{URI: documentURI},
		PreviousResultID: "1",
	})
	if err != nil {
		t.Fatal(err)
	}

	unchanged, ok := report.(unchangedDocumentDiagnosticReport)
	if !ok {
		t.Fatalf("report is %T, want an unchanged report", report)
	}
	if unchanged.ResultID != "1" {
		t.Errorf("result id = %q, want 1", unchanged.ResultID)
	}
}

func TestPullDiagnosticsAfterChange(t *testing.T) {
	service := newTestService()
	initializeWithDiagnostics(t, service, true, "")

	documentURI := sendDidOpen(t, service, "job \"example\" {\n  unknown = true\n}\n")

	if _, err := service.HandleTextDocumentDidChange(context.Background(), &protocol.DidChangeTextDocumentParams{
		TextDocument: protocol.VersionedTextDocumentIdentifier{
			TextDocumentIdentifier: protocol.TextDocumentIdentifier{URI: documentURI},
			Version:                2,
		},
		ContentChanges: []protocol.TextDocumentContentChangeEvent{{
			Text: "job \"example\" {\n  datacenters = [\"dc1\"]\n}\n",
		}},
	}); err != nil {
		t.Fatal(err)
	}

	report, err := service.HandleTextDocumentDiagnostic(context.Background(), &documentDiagnosticParams{
		TextDocument:     protocol.TextDocumentIdentifier{URI: documentURI},
		PreviousResultID: "1",
	})
	if err != nil {
		t.Fatal(err)
	}

	full, ok := report.(fullDocumentDiagnosticReport)
	if !ok {
		t.Fatalf("report is %T, want a full report", report)
	}
	if full.ResultID != "2" {
		t.Errorf("result id = %q, want 2", full.ResultID)
	}
}

func initializeWithDiagnostics(t *testing.T, service *Service, clientSupportsPull bool, mode string) {
	t.Helper()

	textDocument := map[string]any{}
	if clientSupportsPull {
		textDocument["diagnostic"] = map[string]any{}
	}

	params := map[string]any{
		"capabilities": map[string]any{
			"textDocument": textDocument,
		},
	}
	if mode != "" {
		params["initializationOptions"] = map[string]any{
			"diagnostics": map[string]any{"mode": mode},
		}
	}

	req, err := jsonrpc2.NewCall(jsonrpc2.NewStringID("1"), protocol.MethodInitialize, params)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Handle(context.Background(), nil, req); err != nil {
		t.Fatal(err)
	}
}

func sendDidOpen(t *testing.T, service *Service, src string) protocol.DocumentURI {
	t.Helper()

	documentURI := protocol.DocumentURI(uri.File(filepath.Join(t.TempDir(), "pull.nomad")))
	req, err := jsonrpc2.NewNotification(protocol.MethodTextDocumentDidOpen, protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{
			URI:        documentURI,
			LanguageID: "nomad-job",
			Version:    1,
			Text:       src,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Handle(context.Background(), nil, req); err != nil {
		t.Fatal(err)
	}

	return documentURI
}

// notificationsOfType returns the notifications with the given method. It
// exists because the recorder keeps every notification in one slice.
func (r *notificationRecorder) notificationsOfType(method string) []recordedNotification {
	r.mu.Lock()
	defer r.mu.Unlock()

	var result []recordedNotification
	for _, notification := range r.notifications {
		if notification.method == method {
			result = append(result, notification)
		}
	}

	return result
}
