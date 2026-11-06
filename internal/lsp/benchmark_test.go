package lsp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"
)

// benchmarkJobSource returns a job specification of roughly a thousand lines.
func benchmarkJobSource() string {
	var builder strings.Builder

	builder.WriteString("job \"benchmark\" {\n")
	builder.WriteString("  datacenters = [\"dc1\"]\n")
	builder.WriteString("  type        = \"service\"\n\n")

	for group := 0; group < 24; group++ {
		fmt.Fprintf(&builder, "  group \"group-%d\" {\n", group)
		builder.WriteString("    count = 1\n\n")
		for task := 0; task < 3; task++ {
			fmt.Fprintf(&builder, "    task \"task-%d-%d\" {\n", group, task)
			builder.WriteString("      driver = \"docker\"\n\n")
			builder.WriteString("      config {\n")
			builder.WriteString("        image = \"redis:7\"\n")
			builder.WriteString("      }\n\n")
			builder.WriteString("      resources {\n")
			builder.WriteString("        cpu    = 100\n")
			builder.WriteString("        memory = 128\n")
			builder.WriteString("      }\n")
			builder.WriteString("    }\n\n")
		}
		builder.WriteString("  }\n\n")
	}
	builder.WriteString("}\n")

	return builder.String()
}

func openBenchmarkDocument(b testing.TB, service *Service, filePath, source string) protocol.DocumentURI {
	b.Helper()

	documentURI := protocol.DocumentURI(uri.File(filePath))
	_, err := service.HandleTextDocumentDidOpen(context.Background(), &protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{
			URI:        documentURI,
			LanguageID: "nomad-job",
			Version:    1,
			Text:       source,
		},
	})
	if err != nil {
		b.Fatal(err)
	}

	return documentURI
}

func BenchmarkDidOpenJob(b *testing.B) {
	source := benchmarkJobSource()
	if lines := strings.Count(source, "\n"); lines < 1000 {
		b.Fatalf("benchmark document has %d lines, want about a thousand", lines)
	}

	dir := b.TempDir()
	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		service := New(nil, discardLogger())
		openBenchmarkDocument(b, service, filepath.Join(dir, fmt.Sprintf("job-%d.nomad", i)), source)
	}
}

func BenchmarkDidChangeJob(b *testing.B) {
	source := benchmarkJobSource()
	service := New(nil, discardLogger())
	documentURI := openBenchmarkDocument(b, service, filepath.Join(b.TempDir(), "job.nomad"), source)

	versions := int32(1)
	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		versions++
		_, err := service.HandleTextDocumentDidChange(context.Background(), &protocol.DidChangeTextDocumentParams{
			TextDocument: protocol.VersionedTextDocumentIdentifier{
				TextDocumentIdentifier: protocol.TextDocumentIdentifier{URI: documentURI},
				Version:                versions,
			},
			ContentChanges: []protocol.TextDocumentContentChangeEvent{{Text: source}},
		})
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkCompletionJob(b *testing.B) {
	source := benchmarkJobSource()
	service := New(nil, discardLogger())
	documentURI := openBenchmarkDocument(b, service, filepath.Join(b.TempDir(), "job.nomad"), source)

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		_, err := service.HandleTextDocumentCompletion(context.Background(), &protocol.CompletionParams{
			TextDocumentPositionParams: protocol.TextDocumentPositionParams{
				TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
				Position:     protocol.Position{Line: 4, Character: 2},
			},
		})
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkHoverJob(b *testing.B) {
	source := benchmarkJobSource()
	service := New(nil, discardLogger())
	documentURI := openBenchmarkDocument(b, service, filepath.Join(b.TempDir(), "job.nomad"), source)

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		_, err := service.HandleTextDocumentHover(context.Background(), &protocol.HoverParams{
			TextDocumentPositionParams: protocol.TextDocumentPositionParams{
				TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
				Position:     protocol.Position{Line: 4, Character: 2},
			},
		})
		if err != nil {
			b.Fatal(err)
		}
	}
}

// writeBenchmarkWorkspace creates a workspace with the given number of Nomad
// files and one variable file per ten job files.
func writeBenchmarkWorkspace(b *testing.B, dir string, files int) {
	b.Helper()

	source := benchmarkJobSource()
	for i := 0; i < files; i++ {
		if i%10 == 0 {
			name := filepath.Join(dir, fmt.Sprintf("group-%d.vars.hcl", i))
			if err := os.WriteFile(name, []byte(fmt.Sprintf("dc = \"dc%d\"\ncount = %d\n", i, i)), 0o644); err != nil {
				b.Fatal(err)
			}
			continue
		}

		name := filepath.Join(dir, fmt.Sprintf("job-%d.nomad", i))
		if err := os.WriteFile(name, []byte(source), 0o644); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkWorkspaceIndexHundredFiles(b *testing.B) {
	dir := b.TempDir()
	writeBenchmarkWorkspace(b, dir, 100)

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		service := New(nil, discardLogger())
		service.configureWorkspace(rawInitializeParams{
			WorkspaceFolders: workspaceFolders(dir),
		})

		if _, err := service.store.IndexWorkspace(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkWorkspaceCompletionHundredFiles(b *testing.B) {
	dir := b.TempDir()
	writeBenchmarkWorkspace(b, dir, 100)

	service := New(nil, discardLogger())
	service.configureWorkspace(rawInitializeParams{
		WorkspaceFolders: workspaceFolders(dir),
	})
	if _, err := service.store.IndexWorkspace(); err != nil {
		b.Fatal(err)
	}

	jobPath := filepath.Join(dir, "job-1.nomad")
	source, err := os.ReadFile(jobPath)
	if err != nil {
		b.Fatal(err)
	}
	documentURI := openBenchmarkDocument(b, service, jobPath, string(source))

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		_, err := service.HandleTextDocumentCompletion(context.Background(), &protocol.CompletionParams{
			TextDocumentPositionParams: protocol.TextDocumentPositionParams{
				TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
				Position:     protocol.Position{Line: 4, Character: 2},
			},
		})
		if err != nil {
			b.Fatal(err)
		}
	}
}

// TestCompletionLatencyBudget is a regression guard for the completion path.
// It is skipped under the race detector and in short mode, where wall-clock
// timings are not comparable. Run it manually with `make bench-check`.
func TestCompletionLatencyBudget(t *testing.T) {
	if testing.Short() || raceEnabled {
		t.Skip("latency budget is measured without the race detector")
	}

	source := benchmarkJobSource()
	service := New(nil, discardLogger())
	documentURI := openBenchmarkDocument(t, service, filepath.Join(t.TempDir(), "job.nomad"), source)

	const samples = 20
	durations := make([]time.Duration, 0, samples)
	for i := 0; i < samples; i++ {
		start := time.Now()
		if _, err := service.HandleTextDocumentCompletion(context.Background(), &protocol.CompletionParams{
			TextDocumentPositionParams: protocol.TextDocumentPositionParams{
				TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
				Position:     protocol.Position{Line: 4, Character: 2},
			},
		}); err != nil {
			t.Fatal(err)
		}
		durations = append(durations, time.Since(start))
	}

	p95 := percentile(durations, 0.95)
	const budget = 100 * time.Millisecond
	t.Logf("completion p95 = %v over %d samples", p95, samples)

	if p95 > budget {
		t.Errorf("completion p95 = %v, exceeds the %v budget", p95, budget)
	}
}

func percentile(durations []time.Duration, fraction float64) time.Duration {
	sorted := make([]time.Duration, len(durations))
	copy(sorted, durations)
	for i := 1; i < len(sorted); i++ {
		for j := i; j > 0 && sorted[j] < sorted[j-1]; j-- {
			sorted[j], sorted[j-1] = sorted[j-1], sorted[j]
		}
	}

	index := int(float64(len(sorted)-1) * fraction)

	return sorted[index]
}

// BenchmarkRepeatedValidation measures validation when the document has not
// changed, which exercises the validation and path context caches.
func BenchmarkRepeatedValidation(b *testing.B) {
	source := benchmarkJobSource()
	service := New(nil, discardLogger())
	filePath := filepath.Join(b.TempDir(), "job.nomad")
	openBenchmarkDocument(b, service, filePath, source)

	file, err := service.store.GetFile(filePath)
	if err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		if _, err := service.validateDocument(context.Background(), filePath, file, nil); err != nil {
			b.Fatal(err)
		}
	}
}
