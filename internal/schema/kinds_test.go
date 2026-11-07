package schema_test

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/hashicorp/hcl-lang/decoder"
	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl/v2"
	"github.com/loczek/nomad-ls/internal/languages"
	"github.com/loczek/nomad-ls/internal/store"
)

const cursorMarker = "__CURSOR__"

// kindPathDecoder parses a document of the given kind and returns a decoder
// path for it. The store is wired with the default validation settings, so
// schema, type, enum, and deprecation diagnostics all run.
func kindPathDecoder(t *testing.T, languageID languages.LanguageID, src string) *decoder.PathDecoder {
	t.Helper()

	fileName := "test" + suffixForKind(languageID)
	doc := store.NewDocument(languageID)
	_, parseDiags := doc.ParseHCL([]byte(strings.Replace(src, cursorMarker, "", 1)), fileName)
	if parseDiags.HasErrors() {
		t.Fatalf("parse failed: %s", parseDiags.Error())
	}

	st := store.NewStore()
	st.AddFile(fileName, doc)

	dec := decoder.NewDecoder(&st)
	dec.SetContext(decoder.NewDecoderContext())

	pathDec, err := dec.Path(lang.Path{Path: fileName, LanguageID: languageID.String()})
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.UpdateReferences(pathDec, fileName); err != nil {
		t.Fatal(err)
	}

	return pathDec
}

func suffixForKind(languageID languages.LanguageID) string {
	switch languageID {
	case languages.NomadACL:
		return ".nomad.acl"
	case languages.NomadAgent:
		return ".nomad.agent"
	case languages.NomadCSIVolume:
		return ".nomad.csi"
	case languages.NomadDynamicHostVolume:
		return ".nomad.dyn"
	case languages.NomadVolume:
		return ".nomad.volume"
	case languages.NomadNodePool:
		return ".nomad.np"
	case languages.NomadNapespace:
		return ".nomad.ns"
	case languages.NomadResourceQuota:
		return ".nomad.rq"
	case languages.NomadVariable:
		return ".nomad.var"
	case languages.NomadJobVars:
		return ".vars.hcl"
	default:
		return ".nomad"
	}
}

func validateKindSource(t *testing.T, languageID languages.LanguageID, src string) hcl.Diagnostics {
	t.Helper()

	pathDec := kindPathDecoder(t, languageID, src)

	diags, err := pathDec.ValidateFile(context.Background(), "test"+suffixForKind(languageID))
	if err != nil {
		t.Fatal(err)
	}

	return diags
}

func validateKindFile(t *testing.T, languageID languages.LanguageID, path string) hcl.Diagnostics {
	t.Helper()

	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	return validateKindSource(t, languageID, string(src))
}

func requireCleanKind(t *testing.T, languageID languages.LanguageID, src string) {
	t.Helper()

	requireNoDiagnostics(t, validateKindSource(t, languageID, src))
}

func requireKindError(t *testing.T, languageID languages.LanguageID, src, summary, detail string) {
	t.Helper()

	requireDiagnostic(t, validateKindSource(t, languageID, src), hcl.DiagError, summary, detail)
}

// completionAtKindCursor offers candidates at the cursor marker for a
// non-job kind.
func completionAtKindCursor(t *testing.T, languageID languages.LanguageID, src string) lang.Candidates {
	t.Helper()

	offset := strings.Index(src, cursorMarker)
	if offset < 0 {
		t.Fatalf("source has no %q marker", cursorMarker)
	}

	line, column := 1, 1
	for i := 0; i < offset; i++ {
		if src[i] == '\n' {
			line++
			column = 1
			continue
		}
		column++
	}

	pathDec := kindPathDecoder(t, languageID, src)

	candidates, err := pathDec.CompletionAtPos(context.Background(), "test"+suffixForKind(languageID), hcl.Pos{
		Line:   line,
		Column: column,
		Byte:   offset,
	})
	if err != nil {
		t.Fatal(err)
	}

	return candidates
}

func requireCompletion(t *testing.T, candidates lang.Candidates, names ...string) {
	t.Helper()

	got := make(map[string]struct{}, len(candidates.List))
	for _, candidate := range candidates.List {
		got[candidate.Label] = struct{}{}
	}

	for _, name := range names {
		if _, ok := got[name]; !ok {
			labels := make([]string, 0, len(got))
			for label := range got {
				labels = append(labels, label)
			}
			sort.Strings(labels)
			t.Fatalf("completion does not offer %q; got %v", name, labels)
		}
	}
}

// kindFixtureFile returns the path of a fixture in testdata/kinds.
func kindFixtureFile(t *testing.T, name string) string {
	t.Helper()

	return filepath.Join("testdata", "kinds", name)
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
