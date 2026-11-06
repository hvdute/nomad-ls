package lsp

import (
	"context"
	"testing"

	"go.lsp.dev/jsonrpc2"
	"go.lsp.dev/protocol"
)

func TestCompletionAdvertisesTriggersAndResolve(t *testing.T) {
	service := newTestService()

	result, err := service.HandleInitialize(context.Background(), &protocol.InitializedParams{})
	if err != nil {
		t.Fatal(err)
	}

	options := result.Capabilities.CompletionProvider
	if options == nil {
		t.Fatal("completion provider is not advertised")
	}
	if !options.ResolveProvider {
		t.Error("completion resolve provider is not advertised")
	}

	triggers := map[string]bool{}
	for _, trigger := range options.TriggerCharacters {
		triggers[trigger] = true
	}
	for _, want := range []string{"=", ".", "\"", "{", "(", ","} {
		if !triggers[want] {
			t.Errorf("completion trigger %q is not advertised: %v", want, options.TriggerCharacters)
		}
	}
}

func TestCompletionWithoutSnippetSupport(t *testing.T) {
	service := newTestService()
	initializeWithSnippetSupport(t, service, false)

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

	for _, item := range completions.Items {
		if item.InsertTextFormat != protocol.InsertTextFormatPlainText {
			t.Errorf("item %q uses format %v without client snippet support", item.Label, item.InsertTextFormat)
		}
	}
}

func TestCompletionWithSnippetSupport(t *testing.T) {
	service := newTestService()
	initializeWithSnippetSupport(t, service, true)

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

	var snippetItems int
	for _, item := range completions.Items {
		if item.InsertTextFormat == protocol.InsertTextFormatSnippet {
			snippetItems++
		}
	}
	if snippetItems == 0 {
		t.Fatal("no item used snippet insertion with client snippet support")
	}
}

func TestCompletionItemResolveWithoutData(t *testing.T) {
	service := newTestService()

	item := protocol.CompletionItem{Label: "datacenters"}
	resolved, err := service.HandleCompletionItemResolve(context.Background(), &item)
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Label != "datacenters" {
		t.Fatalf("resolve changed the item: %+v", resolved)
	}
}

func TestResolveDataFromGenericJSON(t *testing.T) {
	data := map[string]any{
		"resolveHook": map[string]any{"resolve_hook": "example", "path": "a/b"},
		"path":        "/tmp/example.nomad",
	}

	decoded, ok := resolveData(data)
	if !ok {
		t.Fatal("resolve data was not decoded")
	}
	if decoded.ResolveHook == nil || decoded.ResolveHook.Name != "example" {
		t.Fatalf("resolve hook = %+v, want example", decoded.ResolveHook)
	}
	if decoded.Path != "/tmp/example.nomad" {
		t.Fatalf("path = %q", decoded.Path)
	}
}

func initializeWithSnippetSupport(t *testing.T, service *Service, snippetSupport bool) {
	t.Helper()

	params := map[string]any{
		"capabilities": map[string]any{
			"textDocument": map[string]any{
				"completion": map[string]any{
					"completionItem": map[string]any{
						"snippetSupport": snippetSupport,
					},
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
