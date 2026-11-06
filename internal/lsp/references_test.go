package lsp

import (
	"context"
	"strings"
	"testing"

	"go.lsp.dev/protocol"
)

const referenceSource = `variables {
  dc = "dc1"
}

job "example" {
  datacenters = [var.dc]
}
`

func TestDefinitionForVariableReference(t *testing.T) {
	service := newTestService()
	documentURI := openSource(t, service, referenceSource)

	locations, err := service.HandleTextDocumentDefinition(context.Background(), &protocol.DefinitionParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
			Position:     protocol.Position{Line: 5, Character: 19},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(locations) == 0 {
		t.Fatal("definition returned no locations")
	}

	location := locations[0]
	if !strings.HasSuffix(location.URI.Filename(), "source.nomad") {
		t.Errorf("definition URI = %q", location.URI)
	}
	if location.Range.Start.Line != 1 {
		t.Errorf("definition line = %d, want 1", location.Range.Start.Line)
	}
	if location.Range.Start.Character != 2 || location.Range.End.Character != 4 {
		t.Errorf("definition range = %+v, want the dc attribute name", location.Range)
	}
}

func TestDefinitionWithoutReference(t *testing.T) {
	service := newTestService()
	documentURI := openSource(t, service, referenceSource)

	locations, err := service.HandleTextDocumentDefinition(context.Background(), &protocol.DefinitionParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
			Position:     protocol.Position{Line: 4, Character: 3},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(locations) != 0 {
		t.Fatalf("definition returned %v for a position without a reference", locations)
	}
}

func TestReferencesForVariableDeclaration(t *testing.T) {
	service := newTestService()
	documentURI := openSource(t, service, referenceSource)

	locations, err := service.HandleTextDocumentReferences(context.Background(), &protocol.ReferenceParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
			Position:     protocol.Position{Line: 1, Character: 3},
		},
		Context: protocol.ReferenceContext{IncludeDeclaration: false},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(locations) != 1 {
		t.Fatalf("got %d references, want the single origin: %v", len(locations), locations)
	}
	if locations[0].Range.Start.Line != 5 {
		t.Errorf("reference line = %d, want 5", locations[0].Range.Start.Line)
	}
	if locations[0].Range.Start.Character != 17 {
		t.Errorf("reference character = %d, want 17", locations[0].Range.Start.Character)
	}
}

func TestReferencesIncludeDeclaration(t *testing.T) {
	service := newTestService()
	documentURI := openSource(t, service, referenceSource)

	locations, err := service.HandleTextDocumentReferences(context.Background(), &protocol.ReferenceParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
			Position:     protocol.Position{Line: 1, Character: 3},
		},
		Context: protocol.ReferenceContext{IncludeDeclaration: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(locations) != 2 {
		t.Fatalf("got %d locations, want the origin and the declaration: %v", len(locations), locations)
	}

	var foundDeclaration, foundOrigin bool
	for _, location := range locations {
		if location.Range.Start.Line == 1 {
			foundDeclaration = true
		}
		if location.Range.Start.Line == 5 {
			foundOrigin = true
		}
	}
	if !foundDeclaration || !foundOrigin {
		t.Fatalf("locations = %v, want declaration and origin", locations)
	}
}

func TestReferencesWithoutDeclaration(t *testing.T) {
	service := newTestService()
	documentURI := openSource(t, service, referenceSource)

	locations, err := service.HandleTextDocumentReferences(context.Background(), &protocol.ReferenceParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
			Position:     protocol.Position{Line: 4, Character: 3},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(locations) != 0 {
		t.Fatalf("references returned %v for a position without a target", locations)
	}
}
