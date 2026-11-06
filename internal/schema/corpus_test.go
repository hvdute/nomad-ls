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
)

const (
	corpusDir        = "testdata/corpus"
	corpusInvalidDir = "invalid"
	minCorpusFiles   = 30
)

type expectedDiagnostic struct {
	Summary string `json:"summary"`
	Detail  string `json:"detail"`
	Task    string `json:"task,omitempty"`
	Reason  string `json:"reason,omitempty"`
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
	if len(files) == 0 {
		t.Fatal("invalid corpus is empty")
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

func assertDiagnostics(t *testing.T, rel string, diags hcl.Diagnostics, expected []expectedDiagnostic) {
	t.Helper()

	current := make(map[string]int)
	for _, diag := range diags {
		if diag.Severity != hcl.DiagError {
			continue
		}
		current[diagnosticKey(diag.Summary, diag.Detail)]++
	}

	want := make(map[string]int)
	for _, diag := range expected {
		want[diagnosticKey(diag.Summary, diag.Detail)]++
	}

	for key, count := range current {
		if want[key] < count {
			t.Errorf("%s: unexpected diagnostic (%d): %s", rel, count-want[key], key)
		}
	}
	for key, count := range want {
		if current[key] < count {
			t.Errorf("%s: stale expected diagnostic (%d): %s", rel, count-current[key], key)
		}
	}
}

func diagnosticKey(summary, detail string) string {
	return summary + "\x00" + detail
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

	return diags.Extend(schemaDiags)
}
