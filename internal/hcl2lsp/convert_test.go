package hcl2lsp

import (
	"testing"

	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	schemautils "github.com/loczek/nomad-ls/internal/schemaUtils"
	"go.lsp.dev/protocol"
)

func TestSeverity(t *testing.T) {
	diags := hcl.Diagnostics{
		&hcl.Diagnostic{Severity: hcl.DiagError, Summary: "error"},
		&hcl.Diagnostic{Severity: hcl.DiagWarning, Summary: "warning"},
		&hcl.Diagnostic{Severity: hcl.DiagInvalid, Summary: "invalid"},
	}

	got := Diagnostics(diags)

	want := []protocol.DiagnosticSeverity{
		protocol.DiagnosticSeverityError,
		protocol.DiagnosticSeverityWarning,
		protocol.DiagnosticSeverityInformation,
	}

	for i := range want {
		if got[i].Severity != want[i] {
			t.Errorf("diagnostic %d severity = %v, want %v", i, got[i].Severity, want[i])
		}
	}
}

func TestDiagnosticsMessage(t *testing.T) {
	tests := []struct {
		name    string
		summary string
		detail  string
		want    string
	}{
		{name: "summary only", summary: "summary", want: "summary"},
		{name: "detail only", detail: "detail", want: "detail"},
		{name: "summary and detail", summary: "summary", detail: "detail", want: "summary\n\ndetail"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Diagnostics(hcl.Diagnostics{&hcl.Diagnostic{
				Severity: hcl.DiagError,
				Summary:  tt.summary,
				Detail:   tt.detail,
			}})

			if len(got) != 1 || got[0].Message != tt.want {
				t.Fatalf("message = %q, want %q", got[0].Message, tt.want)
			}
		})
	}
}

func TestDiagnosticsRange(t *testing.T) {
	subject := hcl.Range{
		Filename: "test.hcl",
		Start:    hcl.Pos{Line: 2, Column: 3},
		End:      hcl.Pos{Line: 2, Column: 8},
	}
	contextRange := hcl.Range{
		Filename: "test.hcl",
		Start:    hcl.Pos{Line: 1, Column: 1},
		End:      hcl.Pos{Line: 3, Column: 1},
	}
	expression, exprDiags := hclsyntax.ParseExpression([]byte("var.foo"), "test.hcl", hcl.Pos{Line: 4, Column: 5})
	if exprDiags.HasErrors() {
		t.Fatal(exprDiags)
	}

	tests := []struct {
		name string
		diag hcl.Diagnostic
		want protocol.Range
	}{
		{
			name: "subject",
			diag: hcl.Diagnostic{Subject: &subject},
			want: protocol.Range{
				Start: protocol.Position{Line: 1, Character: 2},
				End:   protocol.Position{Line: 1, Character: 7},
			},
		},
		{
			name: "context when subject is missing",
			diag: hcl.Diagnostic{Context: &contextRange},
			want: protocol.Range{
				Start: protocol.Position{Line: 0, Character: 0},
				End:   protocol.Position{Line: 2, Character: 0},
			},
		},
		{
			name: "expression when both ranges are missing",
			diag: hcl.Diagnostic{Expression: expression},
			want: protocol.Range{
				Start: protocol.Position{Line: 3, Character: 4},
				End:   protocol.Position{Line: 3, Character: 11},
			},
		},
		{
			name: "zero range without any position",
			diag: hcl.Diagnostic{},
			want: protocol.Range{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Diagnostics(hcl.Diagnostics{&tt.diag})
			if len(got) != 1 {
				t.Fatalf("got %d diagnostics, want 1", len(got))
			}
			if got[0].Range != tt.want {
				t.Fatalf("range = %+v, want %+v", got[0].Range, tt.want)
			}
		})
	}
}

func TestCompletionsWithSnippetSupport(t *testing.T) {
	cands := lang.CompleteCandidates([]lang.Candidate{{
		Label: "name",
		TextEdit: lang.TextEdit{
			Range: hcl.Range{
				Start: hcl.Pos{Line: 2, Column: 3},
				End:   hcl.Pos{Line: 2, Column: 4},
			},
			NewText: `name = "value"`,
			Snippet: `name = "${1:value}"`,
		},
		Detail:       "attribute",
		Description:  lang.Markdown("Sets the name."),
		IsDeprecated: true,
		SortText:     "1",
	}})

	withSnippets := CompletionsWithSnippetSupport(cands, true)
	if len(withSnippets) != 1 {
		t.Fatalf("got %d candidates, want 1", len(withSnippets))
	}
	if withSnippets[0].InsertTextFormat != protocol.InsertTextFormatSnippet {
		t.Errorf("snippet format = %v, want snippet", withSnippets[0].InsertTextFormat)
	}
	if withSnippets[0].TextEdit == nil || withSnippets[0].TextEdit.NewText != `name = "${1:value}"` {
		t.Errorf("snippet TextEdit = %+v", withSnippets[0].TextEdit)
	}
	if !withSnippets[0].Deprecated || withSnippets[0].Detail != "attribute" {
		t.Errorf("candidate metadata was not preserved: %+v", withSnippets[0])
	}

	withoutSnippets := CompletionsWithSnippetSupport(cands, false)
	if len(withoutSnippets) != 1 {
		t.Fatalf("got %d candidates, want 1", len(withoutSnippets))
	}
	if withoutSnippets[0].InsertTextFormat != protocol.InsertTextFormatPlainText {
		t.Errorf("plain format = %v, want plain text", withoutSnippets[0].InsertTextFormat)
	}
	if withoutSnippets[0].TextEdit == nil || withoutSnippets[0].TextEdit.NewText != `name = "value"` {
		t.Errorf("plain TextEdit = %+v", withoutSnippets[0].TextEdit)
	}
}

func TestCompletionsWithoutTextEdit(t *testing.T) {
	cands := lang.CompleteCandidates([]lang.Candidate{{Label: "job"}})

	withSnippets := Completions(cands)
	if len(withSnippets) != 1 {
		t.Fatalf("got %d candidates, want 1", len(withSnippets))
	}
	if withSnippets[0].TextEdit != nil {
		t.Errorf("expected no TextEdit, got %+v", withSnippets[0].TextEdit)
	}
	if withSnippets[0].InsertText != "job" {
		t.Errorf("InsertText = %q, want job", withSnippets[0].InsertText)
	}

	withoutSnippets := CompletionsWithSnippetSupport(cands, false)
	if withoutSnippets[0].TextEdit != nil {
		t.Errorf("expected no TextEdit, got %+v", withoutSnippets[0].TextEdit)
	}
	if withoutSnippets[0].InsertText != "job" {
		t.Errorf("InsertText = %q, want job", withoutSnippets[0].InsertText)
	}
}

func TestIsIncomplete(t *testing.T) {
	if IsIncomplete(lang.CompleteCandidates(nil)) {
		t.Error("complete candidate list reported as incomplete")
	}
	if !IsIncomplete(lang.IncompleteCandidates(nil)) {
		t.Error("incomplete candidate list reported as complete")
	}
}

func TestDiagnosticsDeduplicates(t *testing.T) {
	subject := hcl.Range{
		Filename: "test.hcl",
		Start:    hcl.Pos{Line: 2, Column: 3},
		End:      hcl.Pos{Line: 2, Column: 8},
	}
	diag := &hcl.Diagnostic{Severity: hcl.DiagError, Summary: "same", Subject: &subject}

	got := Diagnostics(hcl.Diagnostics{diag, diag})
	if len(got) != 1 {
		t.Fatalf("got %d diagnostics, want 1", len(got))
	}
}

func TestDiagnosticsSortsByRange(t *testing.T) {
	later := hcl.Range{
		Filename: "test.hcl",
		Start:    hcl.Pos{Line: 5, Column: 1},
		End:      hcl.Pos{Line: 5, Column: 4},
	}
	earlier := hcl.Range{
		Filename: "test.hcl",
		Start:    hcl.Pos{Line: 1, Column: 2},
		End:      hcl.Pos{Line: 1, Column: 6},
	}

	got := Diagnostics(hcl.Diagnostics{
		{Severity: hcl.DiagError, Summary: "later", Subject: &later},
		{Severity: hcl.DiagError, Summary: "earlier", Subject: &earlier},
	})

	if len(got) != 2 {
		t.Fatalf("got %d diagnostics, want 2", len(got))
	}
	if got[0].Message != "earlier" || got[1].Message != "later" {
		t.Fatalf("diagnostics not sorted by range: %q, %q", got[0].Message, got[1].Message)
	}
}

func TestDiagnosticsDeprecationTag(t *testing.T) {
	got := Diagnostics(hcl.Diagnostics{&hcl.Diagnostic{
		Severity: hcl.DiagWarning,
		Summary:  "deprecated",
		Extra:    schemautils.DeprecatedDiagnostic{},
	}})

	if len(got) != 1 {
		t.Fatalf("got %d diagnostics, want 1", len(got))
	}
	if len(got[0].Tags) != 1 || got[0].Tags[0] != protocol.DiagnosticTagDeprecated {
		t.Fatalf("tags = %v, want the deprecated tag", got[0].Tags)
	}
}

func TestDiagnosticsNoTagForCurrentConfiguration(t *testing.T) {
	got := Diagnostics(hcl.Diagnostics{&hcl.Diagnostic{
		Severity: hcl.DiagWarning,
		Summary:  "current",
	}})

	if len(got[0].Tags) != 0 {
		t.Fatalf("tags = %v, want none", got[0].Tags)
	}
}

func TestCompletionItemKind(t *testing.T) {
	tests := []struct {
		kind lang.CandidateKind
		want protocol.CompletionItemKind
	}{
		{lang.NilCandidateKind, protocol.CompletionItemKindText},
		{lang.AttributeCandidateKind, protocol.CompletionItemKindProperty},
		{lang.BlockCandidateKind, protocol.CompletionItemKindClass},
		{lang.LabelCandidateKind, protocol.CompletionItemKindValue},
		{lang.BoolCandidateKind, protocol.CompletionItemKindValue},
		{lang.KeywordCandidateKind, protocol.CompletionItemKindKeyword},
		{lang.ListCandidateKind, protocol.CompletionItemKindValue},
		{lang.MapCandidateKind, protocol.CompletionItemKindValue},
		{lang.NumberCandidateKind, protocol.CompletionItemKindValue},
		{lang.ObjectCandidateKind, protocol.CompletionItemKindValue},
		{lang.SetCandidateKind, protocol.CompletionItemKindValue},
		{lang.StringCandidateKind, protocol.CompletionItemKindValue},
		{lang.TupleCandidateKind, protocol.CompletionItemKindValue},
		{lang.ReferenceCandidateKind, protocol.CompletionItemKindReference},
		{lang.FunctionCandidateKind, protocol.CompletionItemKindFunction},
	}

	for _, tt := range tests {
		if got := completionItemKind(tt.kind); got != tt.want {
			t.Errorf("completionItemKind(%d) = %v, want %v", tt.kind, got, tt.want)
		}
	}
}

func TestCompletionsMapCandidateKinds(t *testing.T) {
	cands := lang.CompleteCandidates([]lang.Candidate{
		{Label: "datacenters", Kind: lang.AttributeCandidateKind},
		{Label: "group", Kind: lang.BlockCandidateKind},
	})

	items := Completions(cands)
	if len(items) != 2 {
		t.Fatalf("got %d items, want 2", len(items))
	}
	if items[0].Kind != protocol.CompletionItemKindProperty {
		t.Errorf("attribute kind = %v, want property", items[0].Kind)
	}
	if items[1].Kind != protocol.CompletionItemKindClass {
		t.Errorf("block kind = %v, want class", items[1].Kind)
	}
}

func TestCompletionsIncludeAdditionalTextEdits(t *testing.T) {
	cands := lang.CompleteCandidates([]lang.Candidate{{
		Label: "task",
		TextEdit: lang.TextEdit{
			Range:   hcl.Range{Start: hcl.Pos{Line: 1, Column: 1}, End: hcl.Pos{Line: 1, Column: 5}},
			NewText: "task",
		},
		AdditionalTextEdits: []lang.TextEdit{{
			Range:   hcl.Range{Start: hcl.Pos{Line: 0, Column: 1}, End: hcl.Pos{Line: 0, Column: 1}},
			NewText: "driver = \"docker\"\n",
			Snippet: "driver = \"${1:docker}\"\n",
		}},
	}})

	items := CompletionsWithSnippetSupport(cands, false)
	if len(items) != 1 || len(items[0].AdditionalTextEdits) != 1 {
		t.Fatalf("additional text edits were not converted: %+v", items)
	}
	if got := items[0].AdditionalTextEdits[0].NewText; got != "driver = \"docker\"\n" {
		t.Errorf("additional edit text = %q, want plain text", got)
	}
}

func TestDiagnosticCodes(t *testing.T) {
	tests := []struct {
		summary string
		want    string
	}{
		{"Unexpected attribute", "schema/unexpected-attribute"},
		{"Unexpected block", "schema/unexpected-block"},
		{`Required attribute "driver" not specified`, "schema/missing-required"},
		{`Too few blocks specified for "group"`, "schema/missing-required"},
		{`Not enough labels specified for "job"`, "schema/missing-required"},
		{`Too many blocks specified for "job"`, "schema/too-many"},
		{"Incorrect attribute value type", "validation/type"},
		{"Invalid attribute value", "validation/enum"},
		{`"cron" is deprecated`, "schema/deprecated"},
		{`No declaration found for "var.dc"`, "references/undeclared"},
		{`Unknown task driver "podman"`, "validation/unknown-driver"},
		{"something else", ""},
	}

	for _, tt := range tests {
		got := DiagnosticCode(&hcl.Diagnostic{Summary: tt.summary})
		if got != tt.want {
			t.Errorf("DiagnosticCode(%q) = %q, want %q", tt.summary, got, tt.want)
		}
	}
}

func TestDiagnosticsIncludeCode(t *testing.T) {
	subject := hcl.Range{Start: hcl.Pos{Line: 1, Column: 1}, End: hcl.Pos{Line: 1, Column: 2}}
	got := Diagnostics(hcl.Diagnostics{&hcl.Diagnostic{
		Severity: hcl.DiagError,
		Summary:  "Unexpected attribute",
		Subject:  &subject,
	}})

	if len(got) != 1 || got[0].Code != "schema/unexpected-attribute" {
		t.Fatalf("diagnostic = %+v, want the schema code", got)
	}
}
