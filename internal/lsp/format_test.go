package lsp

import (
	"context"
	"strings"
	"testing"

	"go.lsp.dev/protocol"
)

const formatSourceText = `job "example" {
  group "one" {
    task "t" {
      driver="exec"
    }
  }

  group "two" {
    count=2
  }
}
`

func TestRangeFormattingOnlyChangesTheSelectedBlock(t *testing.T) {
	service := newTestService()
	documentURI := openSource(t, service, formatSourceText)

	edits, err := service.HandleTextDocumentRangeFormatting(context.Background(), &protocol.DocumentRangeFormattingParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
		Range: protocol.Range{
			Start: protocol.Position{Line: 1, Character: 0},
			End:   protocol.Position{Line: 5, Character: 0},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(edits) == 0 {
		t.Fatal("no formatting edits")
	}

	result := applyTextEdits(t, formatSourceText, edits)
	if !strings.Contains(result, `driver = "exec"`) {
		t.Fatalf("the selected block was not formatted:\n%s", result)
	}
	if !strings.Contains(result, "count=2") {
		t.Fatalf("a line outside the range was formatted:\n%s", result)
	}
	for _, edit := range edits {
		if edit.Range.Start.Line < 1 || edit.Range.Start.Line > 4 {
			t.Errorf("edit outside the requested range: %+v", edit.Range)
		}
	}
}

func TestOnTypeFormattingClosingBrace(t *testing.T) {
	service := newTestService()
	src := "job \"example\" {\n  group \"g\" {\n    }\n}\n"
	documentURI := openSource(t, service, src)

	edits, err := service.HandleTextDocumentOnTypeFormatting(context.Background(), &protocol.DocumentOnTypeFormattingParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
		Position:     protocol.Position{Line: 2, Character: 5},
		Ch:           "}",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(edits) != 1 {
		t.Fatalf("got %d edits, want one for the closing brace: %v", len(edits), edits)
	}
	if edits[0].NewText != "  }" {
		t.Fatalf("new text = %q, want the re-indented brace", edits[0].NewText)
	}
}

func TestOnTypeFormattingNewlineRepairsPreviousLine(t *testing.T) {
	service := newTestService()
	src := "job \"example\" {\n  datacenters=[\"dc1\"]\n\n}\n"
	documentURI := openSource(t, service, src)

	edits, err := service.HandleTextDocumentOnTypeFormatting(context.Background(), &protocol.DocumentOnTypeFormattingParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
		Position:     protocol.Position{Line: 2, Character: 0},
		Ch:           "\n",
	})
	if err != nil {
		t.Fatal(err)
	}

	var found bool
	for _, edit := range edits {
		if edit.Range.Start.Line == 1 && edit.NewText == `  datacenters = ["dc1"]` {
			found = true
		}
	}
	if !found {
		t.Fatalf("previous line was not repaired: %v", edits)
	}
}

func TestFormattingHonorsIndentationOptions(t *testing.T) {
	service := newTestService()
	documentURI := openSource(t, service, "job \"example\" {\n  datacenters=[\"dc1\"]\n}\n")

	edits, err := service.HandleTextDocumentFormatting(context.Background(), &protocol.DocumentFormattingParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
		Options:      protocol.FormattingOptions{InsertSpaces: true, TabSize: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(edits) != 1 {
		t.Fatalf("got %d edits, want one", len(edits))
	}
	if !strings.Contains(edits[0].NewText, "    datacenters") {
		t.Fatalf("four-space indentation not used:\n%s", edits[0].NewText)
	}
}

func TestFormattingWithTabs(t *testing.T) {
	service := newTestService()
	documentURI := openSource(t, service, "job \"example\" {\n  datacenters=[\"dc1\"]\n}\n")

	edits, err := service.HandleTextDocumentFormatting(context.Background(), &protocol.DocumentFormattingParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
		Options:      protocol.FormattingOptions{InsertSpaces: false, TabSize: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(edits) != 1 || !strings.Contains(edits[0].NewText, "\tdatacenters") {
		t.Fatalf("tab indentation not used: %v", edits)
	}
}

func TestFormattingCapabilities(t *testing.T) {
	service := newTestService()

	result, err := service.HandleInitialize(context.Background(), &protocol.InitializedParams{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Capabilities.DocumentFormattingProvider == nil {
		t.Error("document formatting is not advertised")
	}
	if result.Capabilities.DocumentRangeFormattingProvider == nil {
		t.Error("range formatting is not advertised")
	}
	onType := result.Capabilities.DocumentOnTypeFormattingProvider
	if onType == nil || onType.FirstTriggerCharacter != "}" {
		t.Fatalf("on-type formatting provider = %+v", onType)
	}
}
