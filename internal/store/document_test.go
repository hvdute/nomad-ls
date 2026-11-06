package store

import (
	"fmt"
	"sync"
	"testing"

	"github.com/loczek/nomad-ls/internal/languages"
)

func TestConcurrentDocumentAccess(t *testing.T) {
	doc := NewDocument(languages.NomadJob)

	const (
		workers    = 4
		iterations = 100
	)

	var wg sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()

			for i := 0; i < iterations; i++ {
				src := fmt.Sprintf("job \"job-%d-%d\" {}", worker, i)
				if i%2 == 0 {
					doc.ParseHCL([]byte(src), "test.nomad")
				} else {
					doc.UpdateHCL([]byte(src), "test.nomad")
				}

				doc.SetVersion(int32(i))
				_ = doc.GetVersion()
				_ = doc.LanguageID()
				_ = doc.HCL()
				_, _ = doc.References()
			}
		}(worker)
	}

	wg.Wait()
}

func TestDocumentHCLAndReferences(t *testing.T) {
	doc := NewDocument(languages.NomadJob)

	file, diags := doc.ParseHCL([]byte(`job "example" {}`), "test.nomad")
	if diags.HasErrors() {
		t.Fatalf("unexpected parse diagnostics: %v", diags)
	}
	if file == nil || doc.HCL() != file {
		t.Fatal("parsed file was not stored")
	}

	targets, origins := doc.References()
	if targets == nil || origins == nil {
		t.Fatal("references should be initialized")
	}
}
