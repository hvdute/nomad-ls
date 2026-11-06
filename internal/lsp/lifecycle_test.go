package lsp

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"go.lsp.dev/jsonrpc2"
	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"
)

func TestHandleInitializedIsANotification(t *testing.T) {
	service := newTestService()

	req, err := jsonrpc2.NewNotification(protocol.MethodInitialized, nil)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := service.Handle(context.Background(), nil, req); err != nil {
		t.Fatalf("initialized returned an error: %v", err)
	}
}

func TestHandleUnknownNotificationIsIgnored(t *testing.T) {
	service := newTestService()

	req, err := jsonrpc2.NewNotification("$/unknownNotification", nil)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := service.Handle(context.Background(), nil, req); err != nil {
		t.Fatalf("unknown notification returned an error: %v", err)
	}
}

func TestHandleUnknownRequestReturnsMethodNotFound(t *testing.T) {
	service := newTestService()

	req, err := jsonrpc2.NewCall(jsonrpc2.NewStringID("1"), "$/unknownRequest", nil)
	if err != nil {
		t.Fatal(err)
	}

	_, err = service.Handle(context.Background(), nil, req)
	if err == nil {
		t.Fatal("expected an error for an unknown request")
	}
}

func TestShutdownThenExitIsClean(t *testing.T) {
	service := newTestService()

	shutdown, err := jsonrpc2.NewCall(jsonrpc2.NewStringID("1"), protocol.MethodShutdown, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Handle(context.Background(), nil, shutdown); err != nil {
		t.Fatal(err)
	}

	exit, err := jsonrpc2.NewNotification(protocol.MethodExit, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Handle(context.Background(), nil, exit); err != nil {
		t.Fatal(err)
	}

	select {
	case <-service.ExitChannel():
	case <-time.After(time.Second):
		t.Fatal("exit notification did not terminate the server")
	}

	if code := service.ExitCode(); code != 0 {
		t.Fatalf("exit code = %d, want 0 after shutdown", code)
	}
}

func TestExitWithoutShutdownIsAnError(t *testing.T) {
	service := newTestService()

	exit, err := jsonrpc2.NewNotification(protocol.MethodExit, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Handle(context.Background(), nil, exit); err != nil {
		t.Fatal(err)
	}

	select {
	case <-service.ExitChannel():
	case <-time.After(time.Second):
		t.Fatal("exit notification did not terminate the server")
	}

	if code := service.ExitCode(); code != 1 {
		t.Fatalf("exit code = %d, want 1 without shutdown", code)
	}
}

func TestInitializeAdvertisesIncrementalSyncAndUTF16(t *testing.T) {
	service := newTestService()

	params := protocol.InitializedParams{}
	req, err := jsonrpc2.NewCall(jsonrpc2.NewStringID("1"), protocol.MethodInitialize, params)
	if err != nil {
		t.Fatal(err)
	}

	result, err := service.Handle(context.Background(), nil, req)
	if err != nil {
		t.Fatal(err)
	}

	initializeResult, ok := result.(*InitializeResult)
	if !ok {
		t.Fatalf("initialize returned %T, want *InitializeResult", result)
	}
	if initializeResult.Capabilities.PositionEncoding != positionEncodingUTF16 {
		t.Errorf("position encoding = %q, want %q",
			initializeResult.Capabilities.PositionEncoding, positionEncodingUTF16)
	}

	sync, ok := initializeResult.Capabilities.TextDocumentSync.(*protocol.TextDocumentSyncOptions)
	if !ok {
		t.Fatalf("textDocumentSync is %T, want *TextDocumentSyncOptions",
			initializeResult.Capabilities.TextDocumentSync)
	}
	if sync.Change != protocol.TextDocumentSyncKindIncremental {
		t.Errorf("sync kind = %v, want incremental", sync.Change)
	}
	if !sync.OpenClose || sync.Save == nil {
		t.Errorf("sync options do not include open/close and save: %+v", sync)
	}
}

func TestIncrementalChangeIsApplied(t *testing.T) {
	service := newTestService()
	service.debounce = time.Hour
	t.Cleanup(service.cancelAllValidations)

	documentURI := protocol.DocumentURI(uri.File(filepath.Join(t.TempDir(), "incremental.nomad")))
	src := "job \"example\" {\n  datacenters = [\"dc1\"]\n}\n"

	if _, err := service.HandleTextDocumentDidOpen(context.Background(), &protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{
			URI:        documentURI,
			LanguageID: "nomad-job",
			Version:    1,
			Text:       src,
		},
	}); err != nil {
		t.Fatal(err)
	}

	replace := protocol.Range{
		Start: protocol.Position{Line: 1, Character: 18},
		End:   protocol.Position{Line: 1, Character: 21},
	}
	didChange(t, service, documentURI, 2, []map[string]any{
		{"range": replace, "text": "dc2"},
	})

	file, err := service.store.GetFile(documentURI.Filename())
	if err != nil {
		t.Fatal(err)
	}

	want := "job \"example\" {\n  datacenters = [\"dc2\"]\n}\n"
	if got := string(file.Content()); got != want {
		t.Fatalf("content = %q, want %q", got, want)
	}
	if file.GetVersion() != 2 {
		t.Fatalf("version = %d, want 2", file.GetVersion())
	}
}

func TestMultipleIncrementalChangesAreAppliedInOrder(t *testing.T) {
	service := newTestService()
	service.debounce = time.Hour
	t.Cleanup(service.cancelAllValidations)

	documentURI := protocol.DocumentURI(uri.File(filepath.Join(t.TempDir(), "ordered.nomad")))
	src := "job \"example\" {\n  datacenters = [\"dc1\"]\n}\n"

	if _, err := service.HandleTextDocumentDidOpen(context.Background(), &protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{
			URI:        documentURI,
			LanguageID: "nomad-job",
			Version:    1,
			Text:       src,
		},
	}); err != nil {
		t.Fatal(err)
	}

	didChange(t, service, documentURI, 2, []map[string]any{
		{
			"range": protocol.Range{
				Start: protocol.Position{Line: 1, Character: 18},
				End:   protocol.Position{Line: 1, Character: 21},
			},
			"text": "dc2",
		},
		{
			"range": protocol.Range{
				Start: protocol.Position{Line: 1, Character: 18},
				End:   protocol.Position{Line: 1, Character: 21},
			},
			"text": "dc3",
		},
	})

	file, err := service.store.GetFile(documentURI.Filename())
	if err != nil {
		t.Fatal(err)
	}

	want := "job \"example\" {\n  datacenters = [\"dc3\"]\n}\n"
	if got := string(file.Content()); got != want {
		t.Fatalf("content = %q, want %q", got, want)
	}
}

func TestFullContentChangeWithoutRange(t *testing.T) {
	service := newTestService()
	service.debounce = time.Hour
	t.Cleanup(service.cancelAllValidations)

	documentURI := protocol.DocumentURI(uri.File(filepath.Join(t.TempDir(), "full.nomad")))

	if _, err := service.HandleTextDocumentDidOpen(context.Background(), &protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{
			URI:        documentURI,
			LanguageID: "nomad-job",
			Version:    1,
			Text:       "job \"one\" {}\n",
		},
	}); err != nil {
		t.Fatal(err)
	}

	didChange(t, service, documentURI, 2, []map[string]any{
		{"text": "job \"two\" {}\n"},
	})

	file, err := service.store.GetFile(documentURI.Filename())
	if err != nil {
		t.Fatal(err)
	}

	if got := string(file.Content()); got != "job \"two\" {}\n" {
		t.Fatalf("content = %q, want the full replacement", got)
	}
}

func TestIncrementalChangeWithNonBMPCharacters(t *testing.T) {
	service := newTestService()
	service.debounce = time.Hour
	t.Cleanup(service.cancelAllValidations)

	documentURI := protocol.DocumentURI(uri.File(filepath.Join(t.TempDir(), "unicode.nomad")))
	src := "job \"😀\" {\n  datacenters = [\"dc1\"]\n}\n"

	if _, err := service.HandleTextDocumentDidOpen(context.Background(), &protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{
			URI:        documentURI,
			LanguageID: "nomad-job",
			Version:    1,
			Text:       src,
		},
	}); err != nil {
		t.Fatal(err)
	}

	didChange(t, service, documentURI, 2, []map[string]any{
		{
			"range": protocol.Range{
				Start: protocol.Position{Line: 1, Character: 18},
				End:   protocol.Position{Line: 1, Character: 21},
			},
			"text": "dc2",
		},
	})

	file, err := service.store.GetFile(documentURI.Filename())
	if err != nil {
		t.Fatal(err)
	}

	want := "job \"😀\" {\n  datacenters = [\"dc2\"]\n}\n"
	if got := string(file.Content()); got != want {
		t.Fatalf("content = %q, want %q", got, want)
	}
}

func TestDidSaveKeepsTheStoredVersion(t *testing.T) {
	service := newTestService()
	service.debounce = time.Hour
	t.Cleanup(service.cancelAllValidations)

	documentURI := protocol.DocumentURI(uri.File(filepath.Join(t.TempDir(), "save.nomad")))
	src := "job \"example\" {\n  datacenters = [\"dc1\"]\n}\n"

	if _, err := service.HandleTextDocumentDidOpen(context.Background(), &protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{
			URI:        documentURI,
			LanguageID: "nomad-job",
			Version:    4,
			Text:       src,
		},
	}); err != nil {
		t.Fatal(err)
	}

	save, err := jsonrpc2.NewNotification(protocol.MethodTextDocumentDidSave, protocol.DidSaveTextDocumentParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
		Text:         src,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Handle(context.Background(), nil, save); err != nil {
		t.Fatal(err)
	}

	file, err := service.store.GetFile(documentURI.Filename())
	if err != nil {
		t.Fatal(err)
	}
	if file.GetVersion() != 4 {
		t.Fatalf("version = %d, want the version from didOpen", file.GetVersion())
	}
}

func didChange(t *testing.T, service *Service, documentURI protocol.DocumentURI, version int32, changes []map[string]any) {
	t.Helper()

	params := map[string]any{
		"textDocument": map[string]any{
			"uri":     documentURI,
			"version": version,
		},
		"contentChanges": changes,
	}

	payload, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}

	req, err := jsonrpc2.NewNotification(protocol.MethodTextDocumentDidChange, json.RawMessage(payload))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Handle(context.Background(), nil, req); err != nil {
		t.Fatal(err)
	}
}
