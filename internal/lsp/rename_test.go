package lsp

import (
	"context"
	"testing"

	"go.lsp.dev/protocol"
)

func TestPrepareRenameOnReference(t *testing.T) {
	service := newTestService()
	documentURI := openSource(t, service, referenceSource)

	rng, err := service.HandleTextDocumentPrepareRename(context.Background(), &protocol.PrepareRenameParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
			Position:     protocol.Position{Line: 5, Character: 19},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	want := protocol.Range{
		Start: protocol.Position{Line: 5, Character: 21},
		End:   protocol.Position{Line: 5, Character: 23},
	}
	if *rng != want {
		t.Fatalf("range = %+v, want %+v", *rng, want)
	}
}

func TestPrepareRenameOnDeclaration(t *testing.T) {
	service := newTestService()
	documentURI := openSource(t, service, referenceSource)

	rng, err := service.HandleTextDocumentPrepareRename(context.Background(), &protocol.PrepareRenameParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
			Position:     protocol.Position{Line: 1, Character: 3},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	want := protocol.Range{
		Start: protocol.Position{Line: 1, Character: 2},
		End:   protocol.Position{Line: 1, Character: 4},
	}
	if *rng != want {
		t.Fatalf("range = %+v, want %+v", *rng, want)
	}
}

func TestPrepareRenameRejectsOtherPositions(t *testing.T) {
	service := newTestService()
	documentURI := openSource(t, service, referenceSource)

	for _, position := range []protocol.Position{
		{Line: 4, Character: 3}, // job type
		{Line: 1, Character: 8}, // the value of the declaration
	} {
		if _, err := service.HandleTextDocumentPrepareRename(context.Background(), &protocol.PrepareRenameParams{
			TextDocumentPositionParams: protocol.TextDocumentPositionParams{
				TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
				Position:     position,
			},
		}); err == nil {
			t.Errorf("position %+v was accepted for rename", position)
		}
	}
}

func TestRenameFromReference(t *testing.T) {
	service := newTestService()
	documentURI := openSource(t, service, referenceSource)

	edit, err := service.HandleTextDocumentRename(context.Background(), &protocol.RenameParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
			Position:     protocol.Position{Line: 5, Character: 19},
		},
		NewName: "region",
	})
	if err != nil {
		t.Fatal(err)
	}

	edits := edit.Changes[documentURI]
	if len(edits) != 2 {
		t.Fatalf("got %d edits, want the declaration and the reference: %+v", len(edits), edits)
	}

	byLine := map[uint32]protocol.TextEdit{}
	for _, textEdit := range edits {
		byLine[textEdit.Range.Start.Line] = textEdit
	}

	declaration, ok := byLine[1]
	if !ok {
		t.Fatalf("declaration edit not found: %+v", edits)
	}
	if declaration.NewText != "region" {
		t.Errorf("declaration text = %q, want region", declaration.NewText)
	}
	if declaration.Range.Start.Character != 2 || declaration.Range.End.Character != 4 {
		t.Errorf("declaration range = %+v", declaration.Range)
	}

	reference, ok := byLine[5]
	if !ok {
		t.Fatalf("reference edit not found: %+v", edits)
	}
	if reference.NewText != "region" {
		t.Errorf("reference text = %q, want region", reference.NewText)
	}
	if reference.Range.Start.Character != 21 || reference.Range.End.Character != 23 {
		t.Errorf("reference range = %+v", reference.Range)
	}
}

func TestRenameFromDeclaration(t *testing.T) {
	service := newTestService()
	documentURI := openSource(t, service, referenceSource)

	edit, err := service.HandleTextDocumentRename(context.Background(), &protocol.RenameParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
			Position:     protocol.Position{Line: 1, Character: 3},
		},
		NewName: "region",
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(edit.Changes[documentURI]) != 2 {
		t.Fatalf("got %+v, want two edits", edit.Changes)
	}
}

func TestRenameRejectsInvalidName(t *testing.T) {
	service := newTestService()
	documentURI := openSource(t, service, referenceSource)

	if _, err := service.HandleTextDocumentRename(context.Background(), &protocol.RenameParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
			Position:     protocol.Position{Line: 5, Character: 19},
		},
		NewName: "1nvalid name",
	}); err == nil {
		t.Fatal("invalid name was accepted")
	}
}

func TestRenameRejectsOtherPositions(t *testing.T) {
	service := newTestService()
	documentURI := openSource(t, service, referenceSource)

	if _, err := service.HandleTextDocumentRename(context.Background(), &protocol.RenameParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
			Position:     protocol.Position{Line: 4, Character: 3},
		},
		NewName: "region",
	}); err == nil {
		t.Fatal("a non-renameable position was accepted")
	}
}
