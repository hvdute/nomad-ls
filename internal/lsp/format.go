package lsp

import (
	"context"
	"strings"

	"github.com/hashicorp/hcl/v2/hclwrite"
	"go.lsp.dev/protocol"

	"github.com/loczek/nomad-ls/internal/hcl2lsp"
)

// HandleTextDocumentRangeFormatting formats the lines touched by the range.
// The whole document is formatted first so that indentation of a nested block
// is correct, then only the lines inside the requested range are returned as
// edits.
func (s *Service) HandleTextDocumentRangeFormatting(ctx context.Context, params *protocol.DocumentRangeFormattingParams) ([]protocol.TextEdit, error) {
	if !s.currentSettings().Formatting.Enabled {
		return nil, nil
	}

	fileName := hcl2lsp.FileName(params.TextDocument)
	file, err := s.store.GetFile(fileName)
	if err != nil {
		return nil, err
	}

	src := file.Content()
	formatted := formatSource(src, params.Options)

	startLine := params.Range.Start.Line
	endLine := params.Range.End.Line
	if params.Range.End.Character == 0 && endLine > startLine {
		endLine--
	}

	return formatLineEdits(src, formatted, startLine, endLine), nil
}

// HandleTextDocumentOnTypeFormatting re-indents and normalizes the line being
// edited. A newline also formats the previous line, which is where an
// attribute was just completed.
func (s *Service) HandleTextDocumentOnTypeFormatting(ctx context.Context, params *protocol.DocumentOnTypeFormattingParams) ([]protocol.TextEdit, error) {
	if !s.currentSettings().Formatting.Enabled {
		return nil, nil
	}
	if params.Ch != "}" && params.Ch != "\n" {
		return nil, nil
	}

	fileName := hcl2lsp.FileName(params.TextDocument)
	file, err := s.store.GetFile(fileName)
	if err != nil {
		return nil, err
	}

	src := file.Content()
	formatted := formatSource(src, params.Options)

	line := params.Position.Line
	startLine := line
	if line > 0 {
		startLine = line - 1
	}

	return formatLineEdits(src, formatted, startLine, line), nil
}

// formatLineEdits compares the original and formatted documents line by line
// and returns edits only for the requested line range. When formatting
// changes the number of lines, no edits are returned: the line mapping would
// no longer be reliable and a partial edit could corrupt the document.
func formatLineEdits(src, formatted []byte, startLine, endLine uint32) []protocol.TextEdit {
	originalLines := strings.Split(string(src), "\n")
	formattedLines := strings.Split(string(formatted), "\n")

	if len(originalLines) != len(formattedLines) {
		return nil
	}
	if startLine > endLine {
		startLine, endLine = endLine, startLine
	}

	lastLine := uint32(len(originalLines) - 1)
	if endLine > lastLine {
		endLine = lastLine
	}

	edits := make([]protocol.TextEdit, 0)
	for line := startLine; line <= endLine; line++ {
		original := originalLines[line]
		formattedLine := formattedLines[line]
		if original == formattedLine {
			continue
		}

		edits = append(edits, protocol.TextEdit{
			Range: protocol.Range{
				Start: protocol.Position{Line: line, Character: 0},
				End: protocol.Position{
					Line:      line,
					Character: utf16Length([]byte(original)),
				},
			},
			NewText: formattedLine,
		})
	}

	return edits
}

// formatSource applies the HCL canonical formatting and then translates the
// leading indentation to the indentation style requested by the client.
func formatSource(src []byte, options protocol.FormattingOptions) []byte {
	formatted := hclwrite.Format(src)

	return applyIndentOptions(formatted, indentUnit(options))
}

// indentUnit returns the string used for one indentation level.
func indentUnit(options protocol.FormattingOptions) string {
	// The zero value means the client did not send options; HCL's own
	// two-space canonical indentation is the safest default.
	if options.TabSize == 0 {
		return "  "
	}

	if options.InsertSpaces {
		return strings.Repeat(" ", int(options.TabSize))
	}

	return "\t"
}

// applyIndentOptions rewrites leading two-space indentation of the HCL
// formatter to the requested indentation.
func applyIndentOptions(src []byte, unit string) []byte {
	lines := strings.Split(string(src), "\n")

	for i, line := range lines {
		spaces := 0
		for spaces < len(line) && line[spaces] == ' ' {
			spaces++
		}
		if spaces == 0 {
			continue
		}

		levels := spaces / 2
		lines[i] = strings.Repeat(unit, levels) + line[spaces:]
	}

	return []byte(strings.Join(lines, "\n"))
}
