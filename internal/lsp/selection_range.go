package lsp

import (
	"context"
	"sort"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"go.lsp.dev/protocol"

	"github.com/loczek/nomad-ls/internal/hcl2lsp"
)

// Selection range requests are not modelled by the protocol package version
// used by this server.
const methodTextDocumentSelectionRange = "textDocument/selectionRange"

// HandleTextDocumentSelectionRange returns the containment chain of every
// requested position: identifier, expression, attribute or block, parent
// block, and the whole file.
func (s *Service) HandleTextDocumentSelectionRange(ctx context.Context, params *protocol.SelectionRangeParams) ([]protocol.SelectionRange, error) {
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
	result := make([]protocol.SelectionRange, 0, len(params.Positions))

	for _, position := range params.Positions {
		hclPos := hcl2lsp.Position(position, src)

		ranges := make([]hcl.Range, 0)
		collectSelectionRanges(body, hclPos, &ranges)

		result = append(result, buildSelectionChain(ranges, src))
	}

	return result, nil
}

// collectSelectionRanges records every AST range which contains pos.
func collectSelectionRanges(body *hclsyntax.Body, pos hcl.Pos, ranges *[]hcl.Range) {
	if body == nil {
		return
	}

	appendRange(ranges, body.SrcRange, pos)

	for _, attr := range body.Attributes {
		appendRange(ranges, attr.NameRange, pos)
		appendRange(ranges, attr.Expr.Range(), pos)
		appendRange(ranges, attr.SrcRange, pos)
	}

	for _, block := range body.Blocks {
		appendRange(ranges, block.TypeRange, pos)
		for _, labelRange := range block.LabelRanges {
			appendRange(ranges, labelRange, pos)
		}
		appendRange(ranges, hcl.Range{
			Filename: block.TypeRange.Filename,
			Start:    block.TypeRange.Start,
			End:      block.CloseBraceRange.End,
		}, pos)

		collectSelectionRanges(block.Body, pos, ranges)
	}
}

func appendRange(ranges *[]hcl.Range, rng hcl.Range, pos hcl.Pos) {
	if !rng.ContainsPos(pos) {
		return
	}
	for _, existing := range *ranges {
		if existing.Start.Byte == rng.Start.Byte && existing.End.Byte == rng.End.Byte {
			return
		}
	}

	*ranges = append(*ranges, rng)
}

// buildSelectionChain builds a parent chain from the innermost range to the
// whole document.
func buildSelectionChain(ranges []hcl.Range, src []byte) protocol.SelectionRange {
	sort.SliceStable(ranges, func(i, j int) bool {
		iSize := ranges[i].End.Byte - ranges[i].Start.Byte
		jSize := ranges[j].End.Byte - ranges[j].Start.Byte
		if iSize != jSize {
			return iSize < jSize
		}

		return ranges[i].Start.Byte > ranges[j].Start.Byte
	})

	parent := &protocol.SelectionRange{
		Range: protocol.Range{
			Start: protocol.Position{},
			End:   hcl2lsp.EndPosition(src),
		},
	}

	for i := len(ranges) - 1; i >= 0; i-- {
		// The whole document range is already the outermost parent.
		if ranges[i].Start.Byte == 0 && ranges[i].End.Byte >= len(src) {
			continue
		}

		parent = &protocol.SelectionRange{
			Range:  hcl2lsp.RangeFromHCL(ranges[i], src),
			Parent: parent,
		}
	}

	return *parent
}
