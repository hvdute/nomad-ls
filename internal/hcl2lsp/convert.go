// Package for converting from hcl to lsp types
package hcl2lsp

import (
	"fmt"
	"sort"
	"strings"

	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl/v2"
	schemautils "github.com/loczek/nomad-ls/internal/schemaUtils"
	"go.lsp.dev/protocol"
)

// Completions converts completion candidates, using snippets when the client
// supports them.
func Completions(cands lang.Candidates) []protocol.CompletionItem {
	return CompletionsWithSource(cands, true, nil)
}

// CompletionsWithSnippetSupport converts completion candidates and chooses
// snippet or plain-text insertion based on what the client supports.
func CompletionsWithSnippetSupport(cands lang.Candidates, snippetSupport bool) []protocol.CompletionItem {
	return CompletionsWithSource(cands, snippetSupport, nil)
}

// CompletionsWithSource converts completion candidates and converts the edit
// ranges with the source of the document so that positions count UTF-16 code
// units.
func CompletionsWithSource(cands lang.Candidates, snippetSupport bool, src []byte) []protocol.CompletionItem {
	completions := make([]protocol.CompletionItem, 0, len(cands.List))

	for _, v := range cands.List {
		item := protocol.CompletionItem{
			Label:            v.Label,
			Kind:             completionItemKind(v.Kind),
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
				Range:   rangeWithSource(v.TextEdit.Range, src),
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

		for _, additional := range v.AdditionalTextEdits {
			item.AdditionalTextEdits = append(item.AdditionalTextEdits, protocol.TextEdit{
				Range:   rangeWithSource(additional.Range, src),
				NewText: additionalText(additional, snippetSupport),
			})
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

// completionItemKind maps an hcl-lang candidate kind onto the LSP completion
// item kind that best describes it.
func completionItemKind(kind lang.CandidateKind) protocol.CompletionItemKind {
	switch kind {
	case lang.AttributeCandidateKind:
		return protocol.CompletionItemKindProperty
	case lang.BlockCandidateKind:
		return protocol.CompletionItemKindClass
	case lang.LabelCandidateKind:
		return protocol.CompletionItemKindValue
	case lang.BoolCandidateKind,
		lang.NumberCandidateKind,
		lang.StringCandidateKind,
		lang.ListCandidateKind,
		lang.MapCandidateKind,
		lang.ObjectCandidateKind,
		lang.SetCandidateKind,
		lang.TupleCandidateKind:
		return protocol.CompletionItemKindValue
	case lang.KeywordCandidateKind:
		return protocol.CompletionItemKindKeyword
	case lang.ReferenceCandidateKind:
		return protocol.CompletionItemKindReference
	case lang.FunctionCandidateKind:
		return protocol.CompletionItemKindFunction
	default:
		return protocol.CompletionItemKindText
	}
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
	return DiagnosticsWithSource(diag, nil)
}

// DiagnosticsWithSource converts HCL diagnostics and converts the ranges with
// the source of the document so that positions count UTF-16 code units.
func DiagnosticsWithSource(diag hcl.Diagnostics, src []byte) []protocol.Diagnostic {
	protocolDiagnostics := make([]protocol.Diagnostic, 0, len(diag))
	seen := make(map[string]struct{}, len(diag))

	for _, v := range diag {
		message := v.Summary
		if v.Detail != "" {
			if message == "" {
				message = v.Detail
			} else {
				message += "\n\n" + v.Detail
			}
		}

		diagnostic := protocol.Diagnostic{
			Source:   "nomad-ls",
			Severity: severity(v.Severity),
			Code:     DiagnosticCode(v),
			Range:    diagnosticRange(v, src),
			Message:  message,
		}

		if isDeprecatedDiagnostic(v) {
			diagnostic.Tags = append(diagnostic.Tags, protocol.DiagnosticTagDeprecated)
		}

		key := diagnosticKey(diagnostic)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}

		protocolDiagnostics = append(protocolDiagnostics, diagnostic)
	}

	// The same mistake can be reported by more than one validator or by both
	// the parser and the schema. Send a stable, position-sorted list.
	sort.SliceStable(protocolDiagnostics, func(i, j int) bool {
		return rangeLess(protocolDiagnostics[i].Range, protocolDiagnostics[j].Range)
	})

	return protocolDiagnostics
}

// DiagnosticCode returns the stable diagnostic code used for filtering and
// code actions. Unknown diagnostics get no code.
func DiagnosticCode(diag *hcl.Diagnostic) string {
	summary := diag.Summary

	switch {
	case strings.HasPrefix(summary, "Unexpected attribute"):
		return "schema/unexpected-attribute"
	case strings.HasPrefix(summary, "Unexpected block"):
		return "schema/unexpected-block"
	case strings.HasPrefix(summary, "Required attribute"),
		strings.HasPrefix(summary, "Too few blocks"),
		strings.HasPrefix(summary, "Not enough labels"):
		return "schema/missing-required"
	case strings.HasPrefix(summary, "Too many blocks"),
		strings.HasPrefix(summary, "Too many labels"):
		return "schema/too-many"
	case strings.HasPrefix(summary, "Incorrect attribute value type"):
		return "validation/type"
	case strings.HasPrefix(summary, "Invalid attribute value"):
		return "validation/enum"
	case strings.HasSuffix(summary, "is deprecated"):
		return "schema/deprecated"
	case strings.HasPrefix(summary, "No declaration found"):
		return "references/undeclared"
	case strings.HasPrefix(summary, "Unknown task driver"):
		return "validation/unknown-driver"
	}

	return ""
}

// isDeprecatedDiagnostic reports whether a validator marked the diagnostic as
// reporting deprecated configuration.
func isDeprecatedDiagnostic(diag *hcl.Diagnostic) bool {
	_, ok := diag.Extra.(schemautils.DeprecatedDiagnostic)

	return ok
}

func diagnosticKey(diagnostic protocol.Diagnostic) string {
	r := diagnostic.Range

	return fmt.Sprintf("%v|%d:%d-%d:%d|%s",
		diagnostic.Severity,
		r.Start.Line, r.Start.Character,
		r.End.Line, r.End.Character,
		diagnostic.Message,
	)
}

func rangeLess(a, b protocol.Range) bool {
	if a.Start.Line != b.Start.Line {
		return a.Start.Line < b.Start.Line
	}
	if a.Start.Character != b.Start.Character {
		return a.Start.Character < b.Start.Character
	}
	if a.End.Line != b.End.Line {
		return a.End.Line < b.End.Line
	}

	return a.End.Character < b.End.Character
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

func diagnosticRange(diag *hcl.Diagnostic, src []byte) protocol.Range {
	if diag.Subject != nil {
		return rangeWithSource(*diag.Subject, src)
	}
	if diag.Context != nil {
		return rangeWithSource(*diag.Context, src)
	}
	if diag.Expression != nil {
		return rangeWithSource(diag.Expression.Range(), src)
	}
	return protocol.Range{}
}

// rangeWithSource converts an HCL range with the document source when it is
// available. Without source the byte-oriented column is the best available
// approximation, which is exact for ASCII documents.
func rangeWithSource(r hcl.Range, src []byte) protocol.Range {
	if len(src) > 0 {
		return RangeFromHCL(r, src)
	}

	return protocol.Range{
		Start: hclPosToProtocolPosition(r.Start),
		End:   hclPosToProtocolPosition(r.End),
	}
}

// additionalText renders the edit text of an additional text edit, choosing
// the snippet form only when the client supports it.
func additionalText(edit lang.TextEdit, snippetSupport bool) string {
	if snippetSupport && edit.Snippet != "" {
		return edit.Snippet
	}
	if edit.NewText != "" {
		return edit.NewText
	}

	return edit.Snippet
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
