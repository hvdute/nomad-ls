package job_test

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/hcl-lang/decoder"
	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl/v2"
	"github.com/loczek/nomad-ls/internal/languages"
	"github.com/loczek/nomad-ls/internal/store"
)

const (
	testFileName = "test.nomad"
	cursorMarker = "__CURSOR__"
)

// jobFixture is a single in-memory job file which can be validated and
// completed against the job schema.
type jobFixture struct {
	doc     *store.Document
	pathDec *decoder.PathDecoder
}

func newJobFixture(t *testing.T, src string) *jobFixture {
	t.Helper()

	doc := store.NewDocument(languages.NomadJob)
	_, parseDiags := doc.ParseHCL([]byte(src), testFileName)
	if parseDiags.HasErrors() {
		t.Fatalf("parse failed: %s", parseDiags.Error())
	}

	st := store.NewStore()
	st.AddFile(testFileName, doc)

	dec := decoder.NewDecoder(&st)
	dec.SetContext(decoder.NewDecoderContext())

	pathDec, err := dec.Path(lang.Path{Path: testFileName, LanguageID: languages.NomadJob.String()})
	if err != nil {
		t.Fatal(err)
	}

	if err := doc.UpdateReferences(pathDec, testFileName); err != nil {
		t.Fatal(err)
	}

	return &jobFixture{doc: doc, pathDec: pathDec}
}

func (f *jobFixture) validate(t *testing.T) hcl.Diagnostics {
	t.Helper()

	diags, err := f.pathDec.ValidateFile(context.Background(), testFileName)
	if err != nil {
		t.Fatal(err)
	}

	return diags
}

func validateJobSource(t *testing.T, src string) hcl.Diagnostics {
	t.Helper()

	return newJobFixture(t, src).validate(t)
}

// completionAtCursor parses a job file where the cursor position is marked
// with cursorMarker and returns the candidates offered at that position.
func completionAtCursor(t *testing.T, src string) lang.Candidates {
	t.Helper()

	offset := strings.Index(src, cursorMarker)
	if offset < 0 {
		t.Fatalf("source has no %q marker", cursorMarker)
	}

	return completionAtOffset(t, strings.Replace(src, cursorMarker, "", 1), offset)
}

func completionAtOffset(t *testing.T, src string, offset int) lang.Candidates {
	t.Helper()

	line, column := 1, 1
	for i := 0; i < offset; i++ {
		if src[i] == '\n' {
			line++
			column = 1
			continue
		}
		column++
	}

	fixture := newJobFixture(t, src)

	candidates, err := fixture.pathDec.CompletionAtPos(context.Background(), testFileName, hcl.Pos{
		Line:   line,
		Column: column,
		Byte:   offset,
	})
	if err != nil {
		t.Fatal(err)
	}

	return candidates
}

func withSeverity(diags hcl.Diagnostics, severity hcl.DiagnosticSeverity) hcl.Diagnostics {
	var filtered hcl.Diagnostics
	for _, diag := range diags {
		if diag.Severity == severity {
			filtered = append(filtered, diag)
		}
	}

	return filtered
}

// requireNoDiagnostics fails when validation reports any diagnostic.
func requireNoDiagnostics(t *testing.T, diags hcl.Diagnostics) {
	t.Helper()

	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %s", diags.Error())
	}
}

// requireDiagnostic fails unless exactly one diagnostic matches the severity
// and contains every substring in summary and detail.
func requireDiagnostic(t *testing.T, diags hcl.Diagnostics, severity hcl.DiagnosticSeverity, summary, detail string) {
	t.Helper()

	var matches hcl.Diagnostics
	for _, diag := range withSeverity(diags, severity) {
		if strings.Contains(diag.Summary, summary) && strings.Contains(diag.Detail, detail) {
			matches = append(matches, diag)
		}
	}

	if len(matches) != 1 {
		t.Fatalf("want one %v diagnostic matching summary %q and detail %q, got %d in:\n%s",
			severity, summary, detail, len(matches), diags.Error())
	}
}

func candidateLabels(candidates lang.Candidates) []string {
	labels := make([]string, 0, len(candidates.List))
	for _, candidate := range candidates.List {
		labels = append(labels, candidate.Label)
	}

	return labels
}

func requireCandidate(t *testing.T, candidates lang.Candidates, label string) {
	t.Helper()

	for _, candidate := range candidates.List {
		if candidate.Label == label {
			return
		}
	}

	t.Fatalf("candidate %q not offered, got %v", label, candidateLabels(candidates))
}

func requireNoCandidate(t *testing.T, candidates lang.Candidates, label string) {
	t.Helper()

	for _, candidate := range candidates.List {
		if candidate.Label == label {
			t.Fatalf("candidate %q offered, got %v", label, candidateLabels(candidates))
		}
	}
}
