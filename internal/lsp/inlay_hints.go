package lsp

import (
	"context"

	"github.com/hashicorp/hcl-lang/schema"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"go.lsp.dev/protocol"

	"github.com/loczek/nomad-ls/internal/hcl2lsp"
	"github.com/loczek/nomad-ls/internal/languages"
)

// Inlay hint requests are not modelled by the protocol package version used
// by this server.
const methodTextDocumentInlayHint = "textDocument/inlayHint"

// inlayHintOptions is the inlay hint capability.
type inlayHintOptions struct {
	ResolveProvider bool `json:"resolveProvider,omitempty"`
}

type inlayHintParams struct {
	TextDocument protocol.TextDocumentIdentifier `json:"textDocument"`
	Range        protocol.Range                  `json:"range"`
}

type inlayHint struct {
	Position     protocol.Position `json:"position"`
	Label        string            `json:"label"`
	Kind         uint8             `json:"kind,omitempty"`
	Tooltip      string            `json:"tooltip,omitempty"`
	PaddingLeft  bool              `json:"paddingLeft,omitempty"`
	PaddingRight bool              `json:"paddingRight,omitempty"`
}

const inlayHintKindType uint8 = 1

// HandleTextDocumentInlayHint shows the required attributes that a body is
// missing. Optional schema defaults are not hinted to keep the editor quiet.
func (s *Service) HandleTextDocumentInlayHint(ctx context.Context, params *inlayHintParams) ([]inlayHint, error) {
	if !s.inlayHintsEnabled() {
		return nil, nil
	}

	fileName := hcl2lsp.FileName(params.TextDocument)
	file, err := s.store.GetFile(fileName)
	if err != nil {
		return nil, err
	}

	body, ok := file.HCL().Body.(*hclsyntax.Body)
	if !ok {
		return nil, nil
	}

	src := file.Content()
	bodySchema, err := languages.ToSchema(file.LanguageID(), file.Content())
	if err != nil {
		return nil, err
	}

	hints := make([]inlayHint, 0)
	collectInlayHints(body, &bodySchema, params.Range, src, &hints)

	return hints, nil
}

func collectInlayHints(body *hclsyntax.Body, bodySchema *schema.BodySchema, requested protocol.Range, src []byte, hints *[]inlayHint) {
	if body == nil || bodySchema == nil {
		return
	}

	position := hcl2lsp.PositionFromHCL(body.SrcRange.Start, src)
	position.Character++

	if positionInRange(position, requested) {
		for name, attrSchema := range bodySchema.Attributes {
			if !attrSchema.IsRequired {
				continue
			}
			if _, ok := body.Attributes[name]; ok {
				continue
			}

			*hints = append(*hints, inlayHint{
				Position:    position,
				Label:       name + " = " + placeholder(attrSchema),
				Kind:        inlayHintKindType,
				Tooltip:     "Required attribute " + name,
				PaddingLeft: true,
			})
		}
	}

	for _, block := range body.Blocks {
		blockSchema, ok := bodySchema.Blocks[block.Type]
		if !ok {
			continue
		}

		collectInlayHints(block.Body, blockSchema.Body, requested, src, hints)
	}
}

func positionInRange(position protocol.Position, requested protocol.Range) bool {
	if position.Line < requested.Start.Line || position.Line > requested.End.Line {
		return false
	}
	if position.Line == requested.Start.Line && position.Character < requested.Start.Character {
		return false
	}
	if position.Line == requested.End.Line && position.Character > requested.End.Character {
		return false
	}

	return true
}

// inlayHintsEnabled reports whether hints are enabled for this client.
func (s *Service) inlayHintsEnabled() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if !s.client.inlayHints {
		return false
	}
	if s.settings.InlayHints.Enabled != nil {
		return *s.settings.InlayHints.Enabled
	}

	return true
}
