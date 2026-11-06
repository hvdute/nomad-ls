package store

import (
	"fmt"
	"sync"
	"testing"

	"github.com/loczek/nomad-ls/internal/languages"
)

func TestConcurrentStoreAccess(t *testing.T) {
	st := NewStore()

	const (
		workers    = 8
		iterations = 100
	)

	var wg sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()

			for i := 0; i < iterations; i++ {
				path := fmt.Sprintf("file-%d", i%4)
				doc := NewDocument(languages.NomadJob)
				doc.SetVersion(int32(i))
				doc.ParseHCL([]byte(fmt.Sprintf("job \"job-%d\" {}", i)), path)

				st.AddFile(path, doc)
				_ = st.Contains(path)
				_ = st.Files()

				if got, err := st.GetFile(path); err == nil {
					_ = got.HCL()
					_ = got.LanguageID()
					_ = got.GetVersion()
					_, _ = got.References()
				}

				st.RemoveFile(path)
			}
		}(worker)
	}

	wg.Wait()
}

func TestDocumentVersion(t *testing.T) {
	doc := NewDocument(languages.NomadJob)
	doc.SetVersion(7)

	if got := doc.GetVersion(); got != 7 {
		t.Fatalf("version = %d, want 7", got)
	}
}
