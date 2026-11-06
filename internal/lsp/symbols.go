package lsp

import (
	"context"

	"github.com/hashicorp/hcl-lang/decoder"
	"github.com/hashicorp/hcl-lang/lang"
	"github.com/zclconf/go-cty/cty"
	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"

	"github.com/loczek/nomad-ls/internal/hcl2lsp"
)

// HandleTextDocumentDocumentSymbol returns the block and attribute symbols of
// a document. Clients that support hierarchical symbols get a tree; the others
// get a flat list with container names.
func (s *Service) HandleTextDocumentDocumentSymbol(ctx context.Context, params *protocol.DocumentSymbolParams) (any, error) {
	fileName := hcl2lsp.FileName(params.TextDocument)
	file, err := s.store.GetFile(fileName)
	if err != nil {
		return nil, err
	}

	dec := decoder.NewDecoder(&s.store)
	pathDec, err := dec.Path(lang.Path{
		Path:       fileName,
		LanguageID: string(file.LanguageID()),
	})
	if err != nil {
		return nil, err
	}

	symbols, err := pathDec.SymbolsInFile(fileName)
	if err != nil {
		return nil, err
	}

	s.mu.RLock()
	hierarchical := s.client.hierarchicalSymbols
	s.mu.RUnlock()

	src := file.Content()
	if hierarchical {
		return documentSymbols(symbols, src), nil
	}

	return flatSymbols(symbols, fileName, src), nil
}

func documentSymbols(symbols []decoder.Symbol, src []byte) []protocol.DocumentSymbol {
	result := make([]protocol.DocumentSymbol, 0, len(symbols))

	for _, symbol := range symbols {
		children := documentSymbols(symbol.NestedSymbols(), src)

		result = append(result, protocol.DocumentSymbol{
			Name:           symbol.Name(),
			Kind:           symbolKind(symbol),
			Range:          hcl2lsp.RangeFromHCL(symbol.Range(), src),
			SelectionRange: hcl2lsp.RangeFromHCL(symbol.Range(), src),
			Children:       children,
		})
	}

	return result
}

func flatSymbols(symbols []decoder.Symbol, fileName string, src []byte) []protocol.SymbolInformation {
	result := make([]protocol.SymbolInformation, 0, len(symbols))

	var flatten func(symbols []decoder.Symbol, container string)
	flatten = func(symbols []decoder.Symbol, container string) {
		for _, symbol := range symbols {
			result = append(result, protocol.SymbolInformation{
				Name: symbol.Name(),
				Kind: symbolKind(symbol),
				Location: protocol.Location{
					URI:   protocol.DocumentURI(uri.File(fileName)),
					Range: hcl2lsp.RangeFromHCL(symbol.Range(), src),
				},
				ContainerName: container,
			})

			flatten(symbol.NestedSymbols(), symbol.Name())
		}
	}

	flatten(symbols, "")

	return result
}

// symbolKind maps a decoded symbol onto an LSP symbol kind. Block types that
// describe actual job structure get a dedicated kind; everything else is an
// object.
func symbolKind(symbol decoder.Symbol) protocol.SymbolKind {
	switch s := symbol.(type) {
	case *decoder.BlockSymbol:
		return blockSymbolKind(s.Type)
	case *decoder.AttributeSymbol:
		if s.ExprKind != nil {
			return exprSymbolKind(s.ExprKind, protocol.SymbolKindProperty)
		}

		return protocol.SymbolKindProperty
	case *decoder.ExprSymbol:
		if s.ExprKind != nil {
			return exprSymbolKind(s.ExprKind, protocol.SymbolKindKey)
		}
	}

	return protocol.SymbolKindObject
}

func blockSymbolKind(blockType string) protocol.SymbolKind {
	switch blockType {
	case "job":
		return protocol.SymbolKindObject
	case "group":
		return protocol.SymbolKindModule
	case "task":
		return protocol.SymbolKindFunction
	case "service", "check":
		return protocol.SymbolKindInterface
	case "variable", "variables", "locals":
		return protocol.SymbolKindNamespace
	case "volume", "network", "resources", "artifact", "template", "vault", "identity",
		"logs", "restart", "reschedule", "migrate", "update", "constraint", "affinity",
		"spread", "scaling", "periodic", "parameterized", "multiregion", "connect",
		"gateway", "meta", "env", "config", "device", "port", "mount_options",
		"change_script", "sidecar_service", "sidecar_task", "lifecycle", "disconnect",
		"ephemeral_disk", "csi_plugin", "numa", "dispatch_payload", "schedule", "action",
		"ui", "consul", "expose", "header", "upstream", "proxy":
		return protocol.SymbolKindStruct
	}

	return protocol.SymbolKindObject
}

func exprSymbolKind(kind lang.SymbolExprKind, fallback protocol.SymbolKind) protocol.SymbolKind {
	switch k := kind.(type) {
	case lang.LiteralTypeKind:
		switch {
		case k.Type.Equals(cty.String):
			return protocol.SymbolKindString
		case k.Type.Equals(cty.Number):
			return protocol.SymbolKindNumber
		case k.Type.Equals(cty.Bool):
			return protocol.SymbolKindBoolean
		}
	case lang.TupleConsExprKind:
		return protocol.SymbolKindArray
	case lang.ObjectConsExprKind:
		return protocol.SymbolKindObject
	case lang.ReferenceExprKind:
		return protocol.SymbolKindVariable
	}

	return fallback
}
