package lsp

import (
	"context"
	"path/filepath"
	"testing"

	"go.lsp.dev/jsonrpc2"
	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"
)

func TestDocumentSymbolsAreHierarchical(t *testing.T) {
	service := newTestService()
	initializeWithHierarchicalSymbols(t, service, true)

	documentURI := openDocument(t, service, GENERIC_NOMAD_FILE_PATH)

	result, err := service.HandleTextDocumentDocumentSymbol(context.Background(), &protocol.DocumentSymbolParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
	})
	if err != nil {
		t.Fatal(err)
	}

	symbols, ok := result.([]protocol.DocumentSymbol)
	if !ok {
		t.Fatalf("result is %T, want []protocol.DocumentSymbol", result)
	}

	job := findDocumentSymbol(symbols, `job "example"`)
	if job == nil {
		t.Fatalf("job symbol not found in %v", symbolNames(symbols))
	}
	if job.Kind != protocol.SymbolKindObject {
		t.Errorf("job kind = %v, want object", job.Kind)
	}

	group := descendantSymbol(job.Children, `group "app"`)
	if group == nil {
		t.Fatalf("group symbol not found in %v", symbolNames(job.Children))
	}

	task := descendantSymbol(group.Children, `task "server"`)
	if task == nil {
		t.Fatalf("task symbol not found in %v", symbolNames(group.Children))
	}

	if !hasDescendant(task.Children, "driver") {
		t.Errorf("task children do not include the driver attribute: %v", symbolNames(task.Children))
	}
	if !hasDescendant(task.Children, "config") {
		t.Errorf("task children do not include the config block: %v", symbolNames(task.Children))
	}
}

func TestDocumentSymbolsAreFlatWithoutClientSupport(t *testing.T) {
	service := newTestService()
	initializeWithHierarchicalSymbols(t, service, false)

	documentURI := openDocument(t, service, GENERIC_NOMAD_FILE_PATH)

	result, err := service.HandleTextDocumentDocumentSymbol(context.Background(), &protocol.DocumentSymbolParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
	})
	if err != nil {
		t.Fatal(err)
	}

	symbols, ok := result.([]protocol.SymbolInformation)
	if !ok {
		t.Fatalf("result is %T, want []protocol.SymbolInformation", result)
	}

	var foundTask bool
	for _, symbol := range symbols {
		if symbol.Name == `task "server"` {
			foundTask = true
			if symbol.ContainerName != `group "app"` {
				t.Errorf("task container = %q, want the group", symbol.ContainerName)
			}
		}
	}
	if !foundTask {
		t.Fatalf("task symbol not found in the flat list: %v", symbolNamesInformation(symbols))
	}
}

func TestDocumentSymbolsEmptyFile(t *testing.T) {
	service := newTestService()
	initializeWithHierarchicalSymbols(t, service, true)

	documentURI := protocol.DocumentURI(uri.File(filepath.Join(t.TempDir(), "empty.nomad")))

	if _, err := service.HandleTextDocumentDidOpen(context.Background(), &protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{
			URI:        documentURI,
			LanguageID: "nomad-job",
			Version:    1,
			Text:       "",
		},
	}); err != nil {
		t.Fatal(err)
	}

	result, err := service.HandleTextDocumentDocumentSymbol(context.Background(), &protocol.DocumentSymbolParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
	})
	if err != nil {
		t.Fatal(err)
	}

	symbols, ok := result.([]protocol.DocumentSymbol)
	if !ok {
		t.Fatalf("result is %T, want []protocol.DocumentSymbol", result)
	}
	if len(symbols) != 0 {
		t.Fatalf("got %d symbols for an empty file, want none", len(symbols))
	}
}

func initializeWithHierarchicalSymbols(t *testing.T, service *Service, hierarchical bool) {
	t.Helper()

	params := map[string]any{
		"capabilities": map[string]any{
			"textDocument": map[string]any{
				"documentSymbol": map[string]any{
					"hierarchicalDocumentSymbolSupport": hierarchical,
				},
			},
		},
	}

	req, err := jsonrpc2.NewCall(jsonrpc2.NewStringID("1"), protocol.MethodInitialize, params)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Handle(context.Background(), nil, req); err != nil {
		t.Fatal(err)
	}
}

func findDocumentSymbol(symbols []protocol.DocumentSymbol, name string) *protocol.DocumentSymbol {
	for i := range symbols {
		if symbols[i].Name == name {
			return &symbols[i]
		}
	}

	return nil
}

func descendantSymbol(symbols []protocol.DocumentSymbol, name string) *protocol.DocumentSymbol {
	for i := range symbols {
		if symbols[i].Name == name {
			return &symbols[i]
		}
		if found := descendantSymbol(symbols[i].Children, name); found != nil {
			return found
		}
	}

	return nil
}

func hasDescendant(symbols []protocol.DocumentSymbol, name string) bool {
	return descendantSymbol(symbols, name) != nil
}

func symbolNames(symbols []protocol.DocumentSymbol) []string {
	names := make([]string, 0, len(symbols))
	for _, symbol := range symbols {
		names = append(names, symbol.Name)
	}

	return names
}

func symbolNamesInformation(symbols []protocol.SymbolInformation) []string {
	names := make([]string, 0, len(symbols))
	for _, symbol := range symbols {
		names = append(names, symbol.Name)
	}

	return names
}
