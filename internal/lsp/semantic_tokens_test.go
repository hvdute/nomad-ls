package lsp

import (
	"context"
	"path/filepath"
	"testing"

	"go.lsp.dev/jsonrpc2"
	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"
)

type absoluteSemanticToken struct {
	line      uint32
	character uint32
	length    uint32
	tokenType protocol.SemanticTokenTypes
	modifiers uint32
}

func TestSemanticTokensCapability(t *testing.T) {
	service := newTestService()
	initializeWithSemanticTokens(t, service)

	result, err := service.HandleInitialize(context.Background(), &protocol.InitializedParams{})
	if err != nil {
		t.Fatal(err)
	}

	options, ok := result.Capabilities.SemanticTokensProvider.(semanticTokensOptions)
	if !ok {
		t.Fatalf("semantic tokens provider is %T, want semanticTokensOptions",
			result.Capabilities.SemanticTokensProvider)
	}
	if !options.Full {
		t.Error("full semantic tokens are not advertised")
	}
	if len(options.Legend.TokenTypes) != len(semanticTokenTypes) {
		t.Errorf("legend token types = %v", options.Legend.TokenTypes)
	}
}

func TestSemanticTokensForGenericFile(t *testing.T) {
	service := newTestService()
	initializeWithSemanticTokens(t, service)

	documentURI := openDocument(t, service, GENERIC_NOMAD_FILE_PATH)

	tokens, err := service.HandleTextDocumentSemanticTokensFull(context.Background(), &protocol.SemanticTokensParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
	})
	if err != nil {
		t.Fatal(err)
	}

	decoded := decodeSemanticTokens(t, tokens.Data)
	if len(decoded) == 0 {
		t.Fatal("no semantic tokens")
	}

	assertToken(t, decoded, 5, 0, protocol.SemanticTokenKeyword)  // job
	assertToken(t, decoded, 6, 2, protocol.SemanticTokenProperty) // datacenters
	assertToken(t, decoded, 13, 2, protocol.SemanticTokenKeyword) // group
	assertToken(t, decoded, 16, 4, protocol.SemanticTokenKeyword) // task
}

func TestSemanticTokensCountUTF16Positions(t *testing.T) {
	service := newTestService()
	initializeWithSemanticTokens(t, service)

	src := "job \"😀\" {\n  datacenters = [\"dc1\"]\n  type        = \"service\"\n}\n"
	documentURI := protocol.DocumentURI(uri.File(filepath.Join(t.TempDir(), "unicode.nomad")))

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

	tokens, err := service.HandleTextDocumentSemanticTokensFull(context.Background(), &protocol.SemanticTokensParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
	})
	if err != nil {
		t.Fatal(err)
	}

	decoded := decodeSemanticTokens(t, tokens.Data)
	assertToken(t, decoded, 1, 2, protocol.SemanticTokenProperty) // datacenters
	assertToken(t, decoded, 2, 2, protocol.SemanticTokenProperty) // type

	// The label token must account for the surrogate pair.
	for _, token := range decoded {
		if token.line == 0 && token.character == 4 {
			if token.length != 4 {
				t.Errorf("label token length = %d, want 4 UTF-16 units", token.length)
			}
			return
		}
	}
	t.Fatalf("label token not found in %+v", decoded)
}

func TestSemanticTokensDoNotOverlap(t *testing.T) {
	service := newTestService()
	initializeWithSemanticTokens(t, service)

	documentURI := openDocument(t, service, GENERIC_NOMAD_FILE_PATH)

	tokens, err := service.HandleTextDocumentSemanticTokensFull(context.Background(), &protocol.SemanticTokensParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
	})
	if err != nil {
		t.Fatal(err)
	}

	decoded := decodeSemanticTokens(t, tokens.Data)
	for i := 1; i < len(decoded); i++ {
		previous := decoded[i-1]
		current := decoded[i]
		if previous.line != current.line {
			continue
		}
		if previous.character+previous.length > current.character {
			t.Errorf("tokens overlap: %+v and %+v", previous, current)
		}
	}
}

func initializeWithSemanticTokens(t *testing.T, service *Service) {
	t.Helper()

	params := map[string]any{
		"capabilities": map[string]any{
			"textDocument": map[string]any{
				"semanticTokens": map[string]any{},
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

func decodeSemanticTokens(t *testing.T, data []uint32) []absoluteSemanticToken {
	t.Helper()

	if len(data)%5 != 0 {
		t.Fatalf("semantic token data length %d is not a multiple of 5", len(data))
	}

	tokens := make([]absoluteSemanticToken, 0, len(data)/5)
	var line uint32
	var character uint32

	for i := 0; i < len(data); i += 5 {
		deltaLine := data[i]
		deltaStart := data[i+1]

		line += deltaLine
		if deltaLine == 0 {
			character += deltaStart
		} else {
			character = deltaStart
		}

		if int(data[i+3]) >= len(semanticTokenTypes) {
			t.Fatalf("token type index %d is outside the legend", data[i+3])
		}

		tokens = append(tokens, absoluteSemanticToken{
			line:      line,
			character: character,
			length:    data[i+2],
			tokenType: semanticTokenTypes[data[i+3]],
			modifiers: data[i+4],
		})
	}

	return tokens
}

func assertToken(t *testing.T, tokens []absoluteSemanticToken, line, character uint32, kind protocol.SemanticTokenTypes) {
	t.Helper()

	for _, token := range tokens {
		if token.line == line && token.character == character {
			if token.tokenType != kind {
				t.Fatalf("token at %d:%d is %q, want %q", line, character, token.tokenType, kind)
			}
			return
		}
	}

	t.Fatalf("token at %d:%d not found in %+v", line, character, tokens)
}
