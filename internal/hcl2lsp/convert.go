// Package for converting from hcl to lsp types
package hcl2lsp

import (
	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl/v2"
	"go.lsp.dev/protocol"
)

// Completions converts completion candidates, using snippets when the client
// supports them.
func Completions(cands lang.Candidates) []protocol.CompletionItem {
	return CompletionsWithSnippetSupport(cands, true)
}

// CompletionsWithSnippetSupport converts completion candidates and chooses
// snippet or plain-text insertion based on what the client supports.
func CompletionsWithSnippetSupport(cands lang.Candidates, snippetSupport bool) []protocol.CompletionItem {
	completions := make([]protocol.CompletionItem, 0, len(cands.List))

	for _, v := range cands.List {
		newKind := v.Kind
		newLabel := v.Label

		switch v.Kind {
		case 14:
			newKind = 2 // constant to function
		case 1:
			newKind = 6 // text to variable
		case 2:
			newKind = 14 // method to keyword
		}

		item := protocol.CompletionItem{
			Label:            newLabel,
			Kind:             protocol.CompletionItemKind(newKind),
			Detail:           v.Detail,
			Deprecated:       v.IsDeprecated,
			InsertTextFormat: protocol.InsertTextFormatPlainText,
			Documentation: protocol.MarkupContent{
				Kind:  "markdown",
				Value: v.Description.Value,
			},
			SortText: v.SortText,
		}

		plainText := v.TextEdit.NewText
		snippetText := v.TextEdit.Snippet
		if plainText == "" {
			plainText = v.Label
		}
		if snippetText == "" {
			snippetText = plainText
		}

		if hasTextEdit(v.TextEdit) {
			item.TextEdit = &protocol.TextEdit{
				Range:   hclRangeToProtocolRange(v.TextEdit.Range),
				NewText: plainText,
			}
		} else {
			item.InsertText = plainText
		}

		if snippetSupport {
			item.InsertTextFormat = protocol.InsertTextFormatSnippet
			if item.TextEdit != nil {
				item.TextEdit.NewText = snippetText
			} else {
				item.InsertText = snippetText
			}
		}

		completions = append(completions, item)
	}

	return completions
}

// IsIncomplete reports whether the client must re-request completions after
// typing more characters.
func IsIncomplete(cands lang.Candidates) bool {
	return !cands.IsComplete
}

func hasTextEdit(edit lang.TextEdit) bool {
	return edit.Snippet != "" || edit.NewText != "" || edit.Range != (hcl.Range{})
}

func Hover(hoverData *lang.HoverData) protocol.Hover {
	return protocol.Hover{
		Contents: protocol.MarkupContent{
			Kind:  protocol.Markdown,
			Value: hoverData.Content.Value,
		},
	}
}

func Signature(signatireData *lang.FunctionSignature) protocol.SignatureHelp {
	params := make([]protocol.ParameterInformation, 0)

	for _, v := range signatireData.Parameters {
		params = append(params, protocol.ParameterInformation{
			Label: v.Name,
		})
	}

	return protocol.SignatureHelp{
		Signatures: []protocol.SignatureInformation{
			{
				Label:      signatireData.Name,
				Parameters: params,
				Documentation: protocol.MarkupContent{
					Kind:  "markdown",
					Value: signatireData.Description.Value,
				},
				ActiveParameter: signatireData.ActiveParameter,
			},
		},
		ActiveParameter: signatireData.ActiveParameter,
		ActiveSignature: 0,
	}
}

func Diagnostics(diag hcl.Diagnostics) []protocol.Diagnostic {
	protocolDiagnostics := make([]protocol.Diagnostic, 0, len(diag))

	for _, v := range diag {
		message := v.Summary
		if v.Detail != "" {
			if message == "" {
				message = v.Detail
			} else {
				message += "\n\n" + v.Detail
			}
		}

		protocolDiagnostics = append(protocolDiagnostics, protocol.Diagnostic{
			Source:   "nomad-ls",
			Severity: severity(v.Severity),
			Range:    diagnosticRange(v),
			Message:  message,
		})
	}

	return protocolDiagnostics
}

func severity(severity hcl.DiagnosticSeverity) protocol.DiagnosticSeverity {
	switch severity {
	case hcl.DiagError:
		return protocol.DiagnosticSeverityError
	case hcl.DiagWarning:
		return protocol.DiagnosticSeverityWarning
	default:
		return protocol.DiagnosticSeverityInformation
	}
}

func diagnosticRange(diag *hcl.Diagnostic) protocol.Range {
	if diag.Subject != nil {
		return hclRangeToProtocolRange(*diag.Subject)
	}
	if diag.Context != nil {
		return hclRangeToProtocolRange(*diag.Context)
	}
	if diag.Expression != nil {
		return hclRangeToProtocolRange(diag.Expression.Range())
	}
	return protocol.Range{}
}

func hclRangeToProtocolRange(r hcl.Range) protocol.Range {
	return protocol.Range{
		Start: hclPosToProtocolPosition(r.Start),
		End:   hclPosToProtocolPosition(r.End),
	}
}

func hclPosToProtocolPosition(pos hcl.Pos) protocol.Position {
	line := pos.Line
	column := pos.Column
	if line < 1 {
		line = 1
	}
	if column < 1 {
		column = 1
	}

	return protocol.Position{
		Line:      uint32(line - 1),
		Character: uint32(column - 1),
	}
}
