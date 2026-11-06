package lsp

import (
	"context"
	"strings"
	"testing"

	"go.lsp.dev/jsonrpc2"
	"go.lsp.dev/protocol"
)

func TestDocumentLinksForJobBlocks(t *testing.T) {
	service := newTestService()
	initializeWithLinks(t, service, true, false)

	documentURI := openDocument(t, service, GENERIC_NOMAD_FILE_PATH)

	links, err := service.HandleTextDocumentDocumentLink(context.Background(), &protocol.DocumentLinkParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(links) == 0 {
		t.Fatal("no document links")
	}

	var foundJob bool
	for _, link := range links {
		if strings.Contains(string(link.Target), "/job-specification/job") {
			foundJob = true
			if link.Range.Start.Line != 5 {
				t.Errorf("job link line = %d, want 5", link.Range.Start.Line)
			}
		}
	}
	if !foundJob {
		t.Fatalf("job documentation link not found in %v", links)
	}
}

func TestDocumentLinkCapability(t *testing.T) {
	service := newTestService()
	initializeWithLinks(t, service, true, false)

	result, err := service.HandleInitialize(context.Background(), &protocol.InitializedParams{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Capabilities.DocumentLinkProvider == nil {
		t.Fatal("document link provider is not advertised")
	}
}

func TestCodeLensesForJobBlocks(t *testing.T) {
	service := newTestService()
	initializeWithLinks(t, service, false, true)

	documentURI := openDocument(t, service, GENERIC_NOMAD_FILE_PATH)

	lenses, err := service.HandleTextDocumentCodeLens(context.Background(), &protocol.CodeLensParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(lenses) == 0 {
		t.Fatal("no code lenses")
	}

	var foundJob bool
	for _, lens := range lenses {
		if lens.Range.Start.Line != 5 {
			continue
		}
		foundJob = true

		if lens.Command == nil {
			t.Fatal("job lens has no command")
		}
		if lens.Command.Command != openDocsCommandID {
			t.Errorf("command = %q, want %q", lens.Command.Command, openDocsCommandID)
		}
		if len(lens.Command.Arguments) != 1 {
			t.Fatalf("arguments = %v, want the docs URL", lens.Command.Arguments)
		}
		url, ok := lens.Command.Arguments[0].(string)
		if !ok || !strings.Contains(url, "/job-specification/job") {
			t.Errorf("argument = %v, want the job docs URL", lens.Command.Arguments[0])
		}
	}
	if !foundJob {
		t.Fatalf("job code lens not found in %v", lenses)
	}
}

func TestCodeLensCapabilityAndCommand(t *testing.T) {
	service := newTestService()
	initializeWithLinks(t, service, false, true)

	result, err := service.HandleInitialize(context.Background(), &protocol.InitializedParams{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Capabilities.CodeLensProvider == nil {
		t.Fatal("code lens provider is not advertised")
	}
	options := result.Capabilities.ExecuteCommandProvider
	if options == nil || !contains(options.Commands, openDocsCommandID) {
		t.Fatalf("execute command provider = %+v", options)
	}
}

func TestExecuteCommandRejectsUnknownCommand(t *testing.T) {
	service := newTestService()

	_, err := service.HandleWorkspaceExecuteCommand(context.Background(), &protocol.ExecuteCommandParams{
		Command: "nomad-ls.unknown",
	})
	if err == nil {
		t.Fatal("expected an error for an unknown command")
	}
}

func TestExecuteCommandRequiresArgument(t *testing.T) {
	service := newTestService()

	_, err := service.HandleWorkspaceExecuteCommand(context.Background(), &protocol.ExecuteCommandParams{
		Command: openDocsCommandID,
	})
	if err == nil {
		t.Fatal("expected an error without a URL argument")
	}
}

func TestExecuteCommandWithoutConnection(t *testing.T) {
	service := newTestService()

	if _, err := service.HandleWorkspaceExecuteCommand(context.Background(), &protocol.ExecuteCommandParams{
		Command:   openDocsCommandID,
		Arguments: []interface{}{"https://developer.hashicorp.com/nomad/docs"},
	}); err != nil {
		t.Fatalf("execute command without a connection returned %v", err)
	}
}

func initializeWithLinks(t *testing.T, service *Service, links, lenses bool) {
	t.Helper()

	textDocument := map[string]any{}
	if links {
		textDocument["documentLink"] = map[string]any{}
	}
	if lenses {
		textDocument["codeLens"] = map[string]any{}
	}

	params := map[string]any{
		"capabilities": map[string]any{
			"textDocument": textDocument,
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

func TestDocumentLinksForArtifactSource(t *testing.T) {
	service := newTestService()
	initializeWithLinks(t, service, true, false)

	src := `job "example" {
  group "g" {
    task "t" {
      driver = "exec"

      artifact {
        source = "https://example.com/file.tar.gz"
      }
    }
  }
}
`
	documentURI := openSource(t, service, src)

	links, err := service.HandleTextDocumentDocumentLink(context.Background(), &protocol.DocumentLinkParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, link := range links {
		if string(link.Target) == "https://example.com/file.tar.gz" {
			if link.Range.Start.Line != 6 {
				t.Errorf("artifact link line = %d, want 6", link.Range.Start.Line)
			}
			return
		}
	}

	t.Fatalf("artifact source link not found in %v", links)
}
