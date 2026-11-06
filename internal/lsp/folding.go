package lsp

import (
	"context"
	"sort"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"go.lsp.dev/protocol"

	"github.com/loczek/nomad-ls/internal/hcl2lsp"
)

// HandleTextDocumentFoldingRange returns folding ranges for block bodies,
// multi-line expressions, and comment runs.
func (s *Service) HandleTextDocumentFoldingRange(ctx context.Context, params *protocol.FoldingRangeParams) ([]protocol.FoldingRange, error) {
	fileName := hcl2lsp.FileName(params.TextDocument)
	file, err := s.store.GetFile(fileName)
	if err != nil {
		return nil, err
	}

	hclFile := file.HCL()
	body, ok := hclFile.Body.(*hclsyntax.Body)
	if !ok {
		return nil, nil
	}

	ranges := make([]protocol.FoldingRange, 0)
	appendBodyFolds(body, &ranges)
	ranges = append(ranges, commentFolds(hclFile.Bytes, fileName)...)

	return normalizeFolds(ranges), nil
}

func appendBodyFolds(body *hclsyntax.Body, ranges *[]protocol.FoldingRange) {
	if body == nil {
		return
	}

	for _, attr := range body.Attributes {
		appendExpressionFolds(attr.Expr, ranges)
	}

	for _, block := range body.Blocks {
		// Fold from the line with the opening brace to the line with the
		// closing brace. A one-line block has nothing to fold.
		start := block.OpenBraceRange.Start.Line
		end := block.CloseBraceRange.Start.Line
		if end > start {
			*ranges = append(*ranges, protocol.FoldingRange{
				StartLine: uint32(start - 1),
				EndLine:   uint32(end - 1),
			})
		}

		appendBodyFolds(block.Body, ranges)
	}
}

func appendExpressionFolds(expr hclsyntax.Expression, ranges *[]protocol.FoldingRange) {
	if expr == nil {
		return
	}

	switch e := expr.(type) {
	case *hclsyntax.ObjectConsExpr:
		appendExprFold(e, ranges)
		for _, item := range e.Items {
			appendExpressionFolds(item.ValueExpr, ranges)
		}
	case *hclsyntax.TupleConsExpr:
		appendExprFold(e, ranges)
		for _, item := range e.ExprList() {
			if syntaxExpr, ok := item.(hclsyntax.Expression); ok {
				appendExpressionFolds(syntaxExpr, ranges)
			}
		}
	case *hclsyntax.TemplateExpr:
		appendExprFold(e, ranges)
	case *hclsyntax.ParenthesesExpr:
		appendExpressionFolds(e.Expression, ranges)
	case *hclsyntax.ConditionalExpr:
		appendExpressionFolds(e.TrueResult, ranges)
		appendExpressionFolds(e.FalseResult, ranges)
	}
}

func appendExprFold(expr hclsyntax.Expression, ranges *[]protocol.FoldingRange) {
	rng := expr.Range()
	start := rng.Start.Line
	end := rng.End.Line
	if rng.End.Column == 1 && end > start {
		// The expression range ends at the start of the next line.
		end--
	}
	if end > start {
		*ranges = append(*ranges, protocol.FoldingRange{
			StartLine: uint32(start - 1),
			EndLine:   uint32(end - 1),
		})
	}
}

// commentFolds groups consecutive comment tokens into folding ranges.
func commentFolds(src []byte, fileName string) []protocol.FoldingRange {
	tokens, diags := hclsyntax.LexConfig(src, fileName, hcl.InitialPos)
	if diags.HasErrors() {
		return nil
	}

	ranges := make([]protocol.FoldingRange, 0)

	runStart := -1
	runEnd := -1

	flush := func() {
		if runStart >= 0 && runEnd > runStart {
			ranges = append(ranges, protocol.FoldingRange{
				StartLine: uint32(runStart),
				EndLine:   uint32(runEnd),
				Kind:      protocol.CommentFoldingRange,
			})
		}
		runStart, runEnd = -1, -1
	}

	for _, token := range tokens {
		if token.Type != hclsyntax.TokenComment {
			continue
		}

		start := token.Range.Start.Line - 1
		end := token.Range.End.Line - 1
		if token.Range.End.Column == 1 && end > start {
			end--
		}

		if runStart >= 0 && (start == runEnd || start == runEnd+1) {
			// The token continues the run, which also covers a multi-line
			// block comment.
			runEnd = end
			continue
		}

		flush()
		runStart, runEnd = start, end
	}

	flush()

	return ranges
}

// normalizeFolds sorts and de-duplicates folding ranges.
func normalizeFolds(ranges []protocol.FoldingRange) []protocol.FoldingRange {
	sort.SliceStable(ranges, func(i, j int) bool {
		if ranges[i].StartLine != ranges[j].StartLine {
			return ranges[i].StartLine < ranges[j].StartLine
		}

		return ranges[i].EndLine < ranges[j].EndLine
	})

	result := make([]protocol.FoldingRange, 0, len(ranges))
	seen := make(map[protocol.FoldingRange]struct{}, len(ranges))

	for _, rng := range ranges {
		if _, ok := seen[rng]; ok {
			continue
		}
		seen[rng] = struct{}{}
		result = append(result, rng)
	}

	return result
}
