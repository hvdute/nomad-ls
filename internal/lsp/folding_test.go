package lsp

import (
	"context"
	"path/filepath"
	"testing"

	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"
)

func TestFoldingRangesForNestedBlocks(t *testing.T) {
	service := newTestService()
	src := `job "example" {
  meta {
    owner = "x"
  }

  group "one" {}

  group "two" {
    task "t" {
      driver = "exec"

      config {
        command = "echo"
      }

      env = {
        A = "1"
        B = "2"
      }
    }
  }
}
`
	documentURI := openSource(t, service, src)

	ranges, err := service.HandleTextDocumentFoldingRange(context.Background(), &protocol.FoldingRangeParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	want := []protocol.FoldingRange{
		{StartLine: 0, EndLine: 21},
		{StartLine: 1, EndLine: 3},
		{StartLine: 7, EndLine: 20},
		{StartLine: 8, EndLine: 19},
		{StartLine: 11, EndLine: 13},
		{StartLine: 15, EndLine: 18},
	}

	if len(ranges) != len(want) {
		t.Fatalf("got %d folding ranges, want %d:\ngot:  %v\nwant: %v", len(ranges), len(want), ranges, want)
	}
	for i := range want {
		if ranges[i] != want[i] {
			t.Errorf("range %d = %+v, want %+v", i, ranges[i], want[i])
		}
	}
}

func TestFoldingRangesSkipSingleLineBlocks(t *testing.T) {
	service := newTestService()
	src := `job "example" {
  group "one" {}
}
`
	documentURI := openSource(t, service, src)

	ranges, err := service.HandleTextDocumentFoldingRange(context.Background(), &protocol.FoldingRangeParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(ranges) != 1 {
		t.Fatalf("got %v, want only the job block", ranges)
	}
	if ranges[0].StartLine != 0 || ranges[0].EndLine != 2 {
		t.Fatalf("job fold = %+v, want 0..2", ranges[0])
	}
}

func TestFoldingRangesForCommentRuns(t *testing.T) {
	service := newTestService()
	src := `# first
# second
# third

job "example" {
  # single

  type = "service"
}

/* block
   comment */
`
	documentURI := openSource(t, service, src)

	ranges, err := service.HandleTextDocumentFoldingRange(context.Background(), &protocol.FoldingRangeParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	var comments []protocol.FoldingRange
	for _, rng := range ranges {
		if rng.Kind == protocol.CommentFoldingRange {
			comments = append(comments, rng)
		}
	}

	want := []protocol.FoldingRange{
		{StartLine: 0, EndLine: 2, Kind: protocol.CommentFoldingRange},
		{StartLine: 10, EndLine: 11, Kind: protocol.CommentFoldingRange},
	}
	if len(comments) != len(want) {
		t.Fatalf("got %v, want %v", comments, want)
	}
	for i := range want {
		if comments[i] != want[i] {
			t.Errorf("comment range %d = %+v, want %+v", i, comments[i], want[i])
		}
	}
}

func TestFoldingRangesForMultiLineExpressions(t *testing.T) {
	service := newTestService()
	src := `job "example" {
  datacenters = [
    "dc1",
    "dc2",
  ]
}
`
	documentURI := openSource(t, service, src)

	ranges, err := service.HandleTextDocumentFoldingRange(context.Background(), &protocol.FoldingRangeParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	found := false
	for _, rng := range ranges {
		if rng.StartLine == 1 && rng.EndLine == 4 {
			found = true
		}
	}
	if !found {
		t.Fatalf("list literal fold not found in %v", ranges)
	}
}

func openSource(t *testing.T, service *Service, src string) protocol.DocumentURI {
	t.Helper()

	documentURI := protocol.DocumentURI(uri.File(filepath.Join(t.TempDir(), "source.nomad")))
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

	return documentURI
}
