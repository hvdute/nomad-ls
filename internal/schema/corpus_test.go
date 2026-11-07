package schema_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/hcl-lang/decoder"
	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl/v2"
	"github.com/loczek/nomad-ls/internal/languages"
	"github.com/loczek/nomad-ls/internal/store"
	"github.com/loczek/nomad-ls/internal/validation"
)

const (
	corpusDir          = "testdata/corpus"
	corpusInvalidDir   = "invalid"
	kindCorpusDir      = "kinds"
	minCorpusFiles     = 30
	minInvalidCorpus   = 20
	minNoFalsePositive = 4
)

type expectedDiagnostic struct {
	Summary  string         `json:"summary"`
	Detail   string         `json:"detail"`
	Severity string         `json:"severity,omitempty"`
	Range    *expectedRange `json:"range,omitempty"`
	Task     string         `json:"task,omitempty"`
	Reason   string         `json:"reason,omitempty"`
}

type expectedRange struct {
	Start expectedPosition `json:"start"`
	End   expectedPosition `json:"end"`
}

type expectedPosition struct {
	Line      uint32 `json:"line"`
	Character uint32 `json:"character"`
}

func (e expectedDiagnostic) diagnosticSeverity() hcl.DiagnosticSeverity {
	switch strings.ToLower(e.Severity) {
	case "", "error":
		return hcl.DiagError
	case "warning", "warn":
		return hcl.DiagWarning
	case "info", "information":
		return hcl.DiagInvalid
	default:
		return hcl.DiagError
	}
}

func validSeverity(severity string) bool {
	switch strings.ToLower(severity) {
	case "", "error", "warning", "warn", "info", "information":
		return true
	default:
		return false
	}
}

type corpusExpectations struct {
	Valid   map[string][]expectedDiagnostic `json:"valid"`
	Invalid map[string][]expectedDiagnostic `json:"invalid"`
}

var corpusTaskPattern = regexp.MustCompile(`^(FND|SPEC|VAL|LSP|WS|KIND|REL)-\d{2}$`)

func TestJobCorpus(t *testing.T) {
	expectations := loadCorpusExpectations(t)

	files := corpusFiles(t, corpusDir, false)
	if len(files) < minCorpusFiles {
		t.Fatalf("corpus has %d files, want at least %d", len(files), minCorpusFiles)
	}

	seen := make(map[string]struct{}, len(files))

	for _, file := range files {
		rel, err := filepath.Rel(corpusDir, file)
		if err != nil {
			t.Fatal(err)
		}
		seen[rel] = struct{}{}

		expected := expectations.Valid[rel]
		for _, diag := range expected {
			if strings.TrimSpace(diag.Reason) == "" {
				t.Errorf("%s: expected diagnostic has no reason: %s", rel, diag.Summary)
			}
			if !corpusTaskPattern.MatchString(diag.Task) {
				t.Errorf("%s: expected diagnostic has invalid task %q", rel, diag.Task)
			}
			if !validSeverity(diag.Severity) {
				t.Errorf("%s: expected diagnostic has invalid severity %q", rel, diag.Severity)
			}
		}

		assertDiagnostics(t, rel, validateJobFile(t, file), expected)
	}

	for rel := range expectations.Valid {
		if _, ok := seen[rel]; !ok {
			t.Errorf("expectations reference missing corpus file %q", rel)
		}
	}
}

func TestInvalidJobCorpus(t *testing.T) {
	expectations := loadCorpusExpectations(t)

	files := corpusFiles(t, filepath.Join(corpusDir, corpusInvalidDir), true)
	if len(files) < minInvalidCorpus {
		t.Fatalf("invalid corpus has %d files, want at least %d", len(files), minInvalidCorpus)
	}

	noFalsePositives := corpusFiles(t, filepath.Join(corpusDir, "no-false-positives"), false)
	if len(noFalsePositives) < minNoFalsePositive {
		t.Fatalf("no-false-positives corpus has %d files, want at least %d", len(noFalsePositives), minNoFalsePositive)
	}

	seen := make(map[string]struct{}, len(files))

	for _, file := range files {
		rel, err := filepath.Rel(corpusDir, file)
		if err != nil {
			t.Fatal(err)
		}
		seen[rel] = struct{}{}

		expected := expectations.Invalid[rel]
		if len(expected) == 0 {
			t.Errorf("%s: invalid fixture has no expected diagnostics", rel)
			continue
		}

		for _, diag := range expected {
			if strings.TrimSpace(diag.Reason) == "" {
				t.Errorf("%s: expected diagnostic has no reason: %s", rel, diag.Summary)
			}
			if !corpusTaskPattern.MatchString(diag.Task) {
				t.Errorf("%s: expected diagnostic has invalid task %q", rel, diag.Task)
			}
			if !validSeverity(diag.Severity) {
				t.Errorf("%s: expected diagnostic has invalid severity %q", rel, diag.Severity)
			}
		}

		assertDiagnostics(t, rel, validateJobFile(t, file), expected)
	}

	for rel := range expectations.Invalid {
		if _, ok := seen[rel]; !ok {
			t.Errorf("expectations reference missing invalid fixture %q", rel)
		}
	}
}

func loadCorpusExpectations(t *testing.T) corpusExpectations {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(corpusDir, "expectations.json"))
	if err != nil {
		t.Fatal(err)
	}

	var expectations corpusExpectations
	if err := json.Unmarshal(data, &expectations); err != nil {
		t.Fatal(err)
	}

	return expectations
}

func corpusFiles(t *testing.T, root string, invalid bool) []string {
	t.Helper()

	var files []string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		if rel, err := filepath.Rel(corpusDir, path); err == nil {
			if rel == kindCorpusDir || strings.HasPrefix(rel, kindCorpusDir+string(filepath.Separator)) {
				return nil
			}
		}
		if !strings.HasSuffix(path, ".nomad") && !strings.HasSuffix(path, ".nomad.hcl") && !strings.HasSuffix(path, ".hcl") {
			return nil
		}
		if !invalid {
			if rel, err := filepath.Rel(corpusDir, path); err == nil && strings.HasPrefix(rel, corpusInvalidDir+string(filepath.Separator)) {
				return nil
			}
		}
		files = append(files, path)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	return files
}

// assertDiagnostics compares the diagnostics of one file with the expected
// list. Missing and unexpected diagnostics both fail the test. Warnings are
// only compared for files that opt in by expecting at least one warning, so
// the valid corpus can still contain deprecated fields.
func assertDiagnostics(t *testing.T, rel string, diags hcl.Diagnostics, expected []expectedDiagnostic) {
	t.Helper()

	includeWarnings := false
	for _, want := range expected {
		if want.diagnosticSeverity() == hcl.DiagWarning {
			includeWarnings = true
		}
	}

	type actualDiagnostic struct {
		diag *hcl.Diagnostic
		used bool
	}

	actual := make([]*actualDiagnostic, 0, len(diags))
	for _, diag := range diags {
		switch diag.Severity {
		case hcl.DiagError:
			actual = append(actual, &actualDiagnostic{diag: diag})
		case hcl.DiagWarning:
			if includeWarnings {
				actual = append(actual, &actualDiagnostic{diag: diag})
			}
		}
	}

	for _, want := range expected {
		matched := false
		for _, got := range actual {
			if got.used {
				continue
			}
			if got.diag.Severity != want.diagnosticSeverity() {
				continue
			}
			if got.diag.Summary != want.Summary || got.diag.Detail != want.Detail {
				continue
			}

			got.used = true
			matched = true
			assertDiagnosticRange(t, rel, want, got.diag)
			break
		}

		if !matched {
			t.Errorf("%s: stale expected %s diagnostic: %s\n\n%s",
				rel, severityName(want.diagnosticSeverity()), want.Summary, want.Detail)
		}
	}

	for _, got := range actual {
		if got.used {
			continue
		}
		t.Errorf("%s: unexpected %s diagnostic: %s\n\n%s",
			rel, severityName(got.diag.Severity), got.diag.Summary, got.diag.Detail)
	}
}

func assertDiagnosticRange(t *testing.T, rel string, want expectedDiagnostic, diag *hcl.Diagnostic) {
	t.Helper()

	if want.Range == nil {
		return
	}
	if diag.Subject == nil {
		t.Errorf("%s: %s has no subject range", rel, want.Summary)
		return
	}

	start := diag.Subject.Start
	end := diag.Subject.End
	got := expectedRange{
		Start: expectedPosition{Line: uint32(start.Line - 1), Character: uint32(start.Column - 1)},
		End:   expectedPosition{Line: uint32(end.Line - 1), Character: uint32(end.Column - 1)},
	}

	if got != *want.Range {
		t.Errorf("%s: %s range = %+v, want %+v", rel, want.Summary, got, *want.Range)
	}
}

func severityName(severity hcl.DiagnosticSeverity) string {
	switch severity {
	case hcl.DiagError:
		return "error"
	case hcl.DiagWarning:
		return "warning"
	default:
		return "info"
	}
}

func validateJobFile(t *testing.T, path string) hcl.Diagnostics {
	t.Helper()

	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	fileName := filepath.Base(path)
	doc := store.NewDocument(languages.NomadJob)
	_, diags := doc.ParseHCL(src, fileName)

	st := store.NewStore()
	st.AddFile(fileName, doc)

	dec := decoder.NewDecoder(&st)
	dec.SetContext(decoder.NewDecoderContext())

	pathDec, err := dec.Path(lang.Path{Path: fileName, LanguageID: languages.NomadJob.String()})
	if err != nil {
		t.Fatal(err)
	}

	if err := doc.UpdateReferences(pathDec, fileName); err != nil {
		t.Fatal(err)
	}

	schemaDiags, err := pathDec.ValidateFile(context.Background(), fileName)
	if err != nil {
		t.Fatal(err)
	}
	diags = diags.Extend(schemaDiags)

	pathContext, err := st.PathContext(lang.Path{Path: fileName, LanguageID: languages.NomadJob.String()})
	if err != nil {
		t.Fatal(err)
	}
	for _, originDiags := range validation.UnreferencedOrigins(context.Background(), pathContext) {
		diags = diags.Extend(originDiags)
	}

	return diags
}
