package lsp

import (
	"context"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl-lang/schema"
	"github.com/zclconf/go-cty/cty"
	"go.lsp.dev/jsonrpc2"
	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"

	"github.com/loczek/nomad-ls/internal/hcl2lsp"
)

func TestCodeActionRemoveUnexpectedAttribute(t *testing.T) {
	src := "job \"example\" {\n  datacenters = [\"dc1\"]\n  unknown     = true\n}\n"

	result := applyCodeAction(t, src, "Remove unexpected attribute")

	if strings.Contains(result, "unknown") {
		t.Fatalf("attribute was not removed:\n%s", result)
	}
	requireNoErrorDiagnostics(t, openSourceDiagnostics(t, result))
}

func TestCodeActionDidYouMean(t *testing.T) {
	src := "job \"example\" {\n  datacentrs = [\"dc1\"]\n}\n"

	result := applyCodeAction(t, src, `Change to "datacenters"`)

	if !strings.Contains(result, "datacenters") {
		t.Fatalf("attribute was not replaced:\n%s", result)
	}
	requireNoErrorDiagnostics(t, openSourceDiagnostics(t, result))
}

func TestCodeActionRemoveUnexpectedBlock(t *testing.T) {
	src := "job \"example\" {\n  bogus {\n    a = 1\n  }\n}\n"

	result := applyCodeAction(t, src, "Remove unexpected block")

	if strings.Contains(result, "bogus") {
		t.Fatalf("block was not removed:\n%s", result)
	}
	requireNoErrorDiagnostics(t, openSourceDiagnostics(t, result))
}

func TestCodeActionAddMissingRequiredAttribute(t *testing.T) {
	src := `job "example" {
  group "g" {
    task "t" {
    }
  }
}
`

	result := applyCodeAction(t, src, `Add required attribute "driver"`)

	if !strings.Contains(result, `driver = "docker"`) {
		t.Fatalf("required attribute was not added:\n%s", result)
	}
	requireNoErrorDiagnostics(t, openSourceDiagnostics(t, result))
}

func TestCodeActionDeclareUndeclaredVariable(t *testing.T) {
	src := "job \"example\" {\n  datacenters = [var.dc]\n}\n"

	result := applyCodeAction(t, src, `Declare var "dc"`)

	if !strings.Contains(result, "variables {") || !strings.Contains(result, `dc = ""`) {
		t.Fatalf("variable was not declared:\n%s", result)
	}

	diags := openSourceDiagnostics(t, result)
	for _, diag := range diags {
		if strings.Contains(diag.Message, "No declaration found") {
			t.Fatalf("undeclared variable diagnostic remains: %v", diags)
		}
	}
}

func TestCodeActionDeclareUndeclaredVariableInExistingBlock(t *testing.T) {
	src := `variables {
  dc = "dc1"
}

job "example" {
  datacenters = [var.dc, var.region]
}
`

	result := applyCodeAction(t, src, `Declare var "region"`)

	if !strings.Contains(result, `region = ""`) {
		t.Fatalf("variable was not declared:\n%s", result)
	}
	if strings.Count(result, "variables {") != 1 {
		t.Fatalf("a second variables block was added:\n%s", result)
	}
}

func TestCodeActionFormatDocument(t *testing.T) {
	src := "job \"example\" {\n  datacenters=[\"dc1\"]\n}\n"

	service := newTestService()
	documentURI, diags := openWithDiagnostics(t, service, src)

	actions, err := service.HandleTextDocumentCodeAction(context.Background(), &protocol.CodeActionParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
		Context:      protocol.CodeActionContext{Diagnostics: diags},
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, action := range actions {
		if action.Title != "Format document" {
			continue
		}
		if action.Edit == nil {
			t.Fatal("format action has no edit")
		}
		edits := action.Edit.Changes[documentURI]
		result := applyTextEdits(t, src, edits)
		if !strings.Contains(result, `datacenters = ["dc1"]`) {
			t.Fatalf("formatting did not normalize the attribute:\n%s", result)
		}
		return
	}

	t.Fatalf("format action not found in %v", actionTitles(actions))
}

func TestCodeActionOnlyFilter(t *testing.T) {
	src := "job \"example\" {\n  datacenters=[\"dc1\"]\n}\n"

	service := newTestService()
	documentURI, diags := openWithDiagnostics(t, service, src)

	actions, err := service.HandleTextDocumentCodeAction(context.Background(), &protocol.CodeActionParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
		Context: protocol.CodeActionContext{
			Diagnostics: diags,
			Only:        []protocol.CodeActionKind{protocol.QuickFix},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, action := range actions {
		if action.Kind != protocol.QuickFix {
			t.Fatalf("action %q has kind %q despite the quickfix filter", action.Title, action.Kind)
		}
	}
}

func TestDeprecatedReplacementRequiresSameShape(t *testing.T) {
	oldSchema := &schema.AttributeSchema{
		Description: lang.Markdown("**Deprecated:** use `new_field` instead."),
		Constraint:  schema.LiteralType{Type: cty.String},
	}
	bodySchema := &schema.BodySchema{
		Attributes: map[string]*schema.AttributeSchema{
			"new_field": {Constraint: schema.LiteralType{Type: cty.String}},
		},
	}

	if got := deprecatedReplacement(oldSchema, bodySchema); got != "new_field" {
		t.Fatalf("replacement = %q, want new_field", got)
	}

	bodySchema.Attributes["new_field"] = &schema.AttributeSchema{
		Constraint: schema.LiteralType{Type: cty.List(cty.String)},
	}
	if got := deprecatedReplacement(oldSchema, bodySchema); got != "" {
		t.Fatalf("replacement = %q for a different shape", got)
	}

	oldSchema.Description = lang.Markdown("**Deprecated:** use `new_field` instead, which has the opposite meaning.")
	if got := deprecatedReplacement(oldSchema, bodySchema); got != "" {
		t.Fatalf("replacement = %q for an opposite-meaning field", got)
	}
}

func applyCodeAction(t *testing.T, src, title string) string {
	t.Helper()

	service := newTestService()
	documentURI, diags := openWithDiagnostics(t, service, src)

	actions, err := service.HandleTextDocumentCodeAction(context.Background(), &protocol.CodeActionParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
		Context:      protocol.CodeActionContext{Diagnostics: diags},
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, action := range actions {
		if action.Title != title {
			continue
		}
		if action.Edit == nil {
			t.Fatalf("action %q has no edit", title)
		}

		return applyTextEdits(t, src, action.Edit.Changes[documentURI])
	}

	t.Fatalf("action %q not found in %v", title, actionTitles(actions))
	return ""
}

func openWithDiagnostics(t *testing.T, service *Service, src string) (protocol.DocumentURI, []protocol.Diagnostic) {
	t.Helper()

	documentURI := protocol.DocumentURI(uri.File(filepath.Join(t.TempDir(), "code_action.nomad")))
	diags, err := service.HandleTextDocumentDidOpen(context.Background(), &protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{
			URI:        documentURI,
			LanguageID: "nomad-job",
			Version:    1,
			Text:       src,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if diags == nil {
		return documentURI, nil
	}

	return documentURI, *diags
}

func applyTextEdits(t *testing.T, src string, edits []protocol.TextEdit) string {
	t.Helper()

	type byteEdit struct {
		start int
		end   int
		text  string
	}

	converted := make([]byteEdit, 0, len(edits))
	for _, edit := range edits {
		converted = append(converted, byteEdit{
			start: hcl2lsp.ByteOffset(edit.Range.Start, []byte(src)),
			end:   hcl2lsp.ByteOffset(edit.Range.End, []byte(src)),
			text:  edit.NewText,
		})
	}

	// Apply from the end of the document so earlier offsets stay valid.
	sort.Slice(converted, func(i, j int) bool {
		return converted[i].start > converted[j].start
	})

	result := src
	for _, edit := range converted {
		result = result[:edit.start] + edit.text + result[edit.end:]
	}

	return result
}

func actionTitles(actions []protocol.CodeAction) []string {
	titles := make([]string, 0, len(actions))
	for _, action := range actions {
		titles = append(titles, action.Title)
	}

	return titles
}

func TestCodeActionCapability(t *testing.T) {
	service := newTestService()

	params := map[string]any{
		"capabilities": map[string]any{
			"textDocument": map[string]any{
				"codeAction": map[string]any{
					"codeActionLiteralSupport": map[string]any{
						"codeActionKind": map[string]any{"valueSet": []string{"quickfix"}},
					},
				},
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

	result, err := service.HandleInitialize(context.Background(), &protocol.InitializedParams{})
	if err != nil {
		t.Fatal(err)
	}

	options, ok := result.Capabilities.CodeActionProvider.(*protocol.CodeActionOptions)
	if !ok {
		t.Fatalf("code action provider is %T, want *protocol.CodeActionOptions",
			result.Capabilities.CodeActionProvider)
	}
	if !containsKind(options.CodeActionKinds, protocol.QuickFix) {
		t.Fatalf("quickfix is not advertised: %v", options.CodeActionKinds)
	}
}

func containsKind(kinds []protocol.CodeActionKind, want protocol.CodeActionKind) bool {
	for _, kind := range kinds {
		if kind == want {
			return true
		}
	}

	return false
}
