package lsp

import (
	"context"
	"testing"

	"go.lsp.dev/jsonrpc2"
	"go.lsp.dev/protocol"
)

func TestSelectionRangeChain(t *testing.T) {
	service := newTestService()
	documentURI := openSource(t, service, referenceSource)

	ranges, err := service.HandleTextDocumentSelectionRange(context.Background(), &protocol.SelectionRangeParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
		Positions:    []protocol.Position{{Line: 5, Character: 19}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(ranges) != 1 {
		t.Fatalf("got %d selection ranges, want one", len(ranges))
	}

	chain := flattenSelectionRange(&ranges[0])
	if len(chain) < 4 {
		t.Fatalf("chain is too short: %v", chain)
	}

	for i := 1; i < len(chain); i++ {
		parent := chain[i]
		child := chain[i-1]
		if parent.Start.Line > child.Start.Line ||
			(parent.Start.Line == child.Start.Line && parent.Start.Character > child.Start.Character) {
			t.Fatalf("parent %d does not contain child: %+v vs %+v", i, parent, child)
		}
		if parent.End.Line < child.End.Line ||
			(parent.End.Line == child.End.Line && parent.End.Character < child.End.Character) {
			t.Fatalf("parent %d does not contain child: %+v vs %+v", i, parent, child)
		}
	}

	innermost := chain[0]
	if innermost.Start.Line != 5 || innermost.Start.Character != 16 {
		t.Errorf("innermost range = %+v, want the expression range", innermost)
	}

	outermost := chain[len(chain)-1]
	if outermost.Start != (protocol.Position{}) {
		t.Errorf("outermost range = %+v, want the whole file", outermost)
	}
}

func TestSelectionRangeOnAttributeName(t *testing.T) {
	service := newTestService()
	documentURI := openSource(t, service, referenceSource)

	ranges, err := service.HandleTextDocumentSelectionRange(context.Background(), &protocol.SelectionRangeParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
		Positions:    []protocol.Position{{Line: 5, Character: 4}},
	})
	if err != nil {
		t.Fatal(err)
	}

	innermost := ranges[0].Range
	if innermost.Start.Character != 2 || innermost.End.Character != 13 {
		t.Fatalf("innermost range = %+v, want the attribute name", innermost)
	}
}

func TestSelectionRangeForMultiplePositions(t *testing.T) {
	service := newTestService()
	documentURI := openSource(t, service, referenceSource)

	ranges, err := service.HandleTextDocumentSelectionRange(context.Background(), &protocol.SelectionRangeParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
		Positions: []protocol.Position{
			{Line: 1, Character: 3},
			{Line: 5, Character: 19},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(ranges) != 2 {
		t.Fatalf("got %d ranges, want one per position", len(ranges))
	}
}

func TestInlayHintsForMissingRequiredAttribute(t *testing.T) {
	service := newTestService()
	initializeWithInlayHints(t, service, true, nil)

	src := "job \"example\" {\n  group \"g\" {\n    task \"t\" {\n    }\n  }\n}\n"
	documentURI := openSource(t, service, src)

	hints, err := service.HandleTextDocumentInlayHint(context.Background(), &inlayHintParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
		Range: protocol.Range{
			Start: protocol.Position{Line: 0, Character: 0},
			End:   protocol.Position{Line: 5, Character: 1},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(hints) != 1 {
		t.Fatalf("got %d hints, want one for the missing driver: %v", len(hints), hints)
	}
	if hints[0].Label != `driver = "docker"` {
		t.Errorf("hint label = %q", hints[0].Label)
	}
	if hints[0].Position.Line != 2 {
		t.Errorf("hint line = %d, want the task body", hints[0].Position.Line)
	}
}

func TestInlayHintsRespectRange(t *testing.T) {
	service := newTestService()
	initializeWithInlayHints(t, service, true, nil)

	src := "job \"example\" {\n  group \"g\" {\n    task \"t\" {\n    }\n  }\n}\n"
	documentURI := openSource(t, service, src)

	hints, err := service.HandleTextDocumentInlayHint(context.Background(), &inlayHintParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
		Range: protocol.Range{
			Start: protocol.Position{Line: 0, Character: 0},
			End:   protocol.Position{Line: 1, Character: 0},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(hints) != 0 {
		t.Fatalf("got %d hints outside the requested range: %v", len(hints), hints)
	}
}

func TestInlayHintsDisabledBySettings(t *testing.T) {
	service := newTestService()
	disabled := false
	initializeWithInlayHints(t, service, true, &disabled)

	src := "job \"example\" {\n  group \"g\" {\n    task \"t\" {\n    }\n  }\n}\n"
	documentURI := openSource(t, service, src)

	hints, err := service.HandleTextDocumentInlayHint(context.Background(), &inlayHintParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
		Range: protocol.Range{
			Start: protocol.Position{Line: 0, Character: 0},
			End:   protocol.Position{Line: 5, Character: 1},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(hints) != 0 {
		t.Fatalf("disabled hints were returned: %v", hints)
	}

	result, err := service.HandleInitialize(context.Background(), &protocol.InitializedParams{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Capabilities.InlayHintProvider != nil {
		t.Fatal("inlay hints are advertised while disabled")
	}
}

func TestInlayHintAndSelectionRangeCapabilities(t *testing.T) {
	service := newTestService()
	initializeWithInlayHints(t, service, true, nil)

	result, err := service.HandleInitialize(context.Background(), &protocol.InitializedParams{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Capabilities.InlayHintProvider == nil {
		t.Fatal("inlay hints are not advertised")
	}
	if result.Capabilities.SelectionRangeProvider == nil {
		t.Fatal("selection ranges are not advertised")
	}
}

func initializeWithInlayHints(t *testing.T, service *Service, clientSupportsInlayHints bool, enabled *bool) {
	t.Helper()

	textDocument := map[string]any{}
	if clientSupportsInlayHints {
		textDocument["inlayHint"] = map[string]any{}
	}

	params := map[string]any{
		"capabilities": map[string]any{
			"textDocument": textDocument,
		},
	}
	if enabled != nil {
		params["initializationOptions"] = map[string]any{
			"inlayHints": map[string]any{"enabled": *enabled},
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

func flattenSelectionRange(selection *protocol.SelectionRange) []protocol.Range {
	ranges := make([]protocol.Range, 0)
	for current := selection; current != nil; current = current.Parent {
		ranges = append(ranges, current.Range)
	}

	return ranges
}
