package store

import (
	"errors"
	"sync"

	"github.com/hashicorp/hcl-lang/decoder"
)

// Store holds open documents and the workspace index. All methods are safe
// for concurrent use.
type Store struct {
	mu    sync.RWMutex
	files map[string]*Document

	// folders are the workspace folders to index.
	folders []string

	// index caches the metadata and variable declarations of workspace files.
	index map[string]*IndexedFile

	// variableFilePatterns holds the configured variable file globs.
	variableFilePatterns []string

	// validation selects the enabled validator groups.
	validation ValidationSettings

	// indexRevision changes whenever the workspace index changes.
	indexRevision uint64

	// settingsRevision changes whenever the validator settings change.
	settingsRevision uint64

	// pathContexts caches the decoder path context per document. The entry is
	// invalidated by the document, index, and settings revisions.
	pathContexts map[string]cachedPathContext
}

type cachedPathContext struct {
	documentRevision   uint64
	referencesRevision uint64
	indexRevision      uint64
	settingsRevision   uint64
	context            *decoder.PathContext
}

// ValidationSettings selects the validator groups that run for a document.
// The zero value disables every group; use DefaultValidationSettings for the
// documented defaults.
type ValidationSettings struct {
	Schema         bool
	AttributeTypes bool
	AllowedValues  bool
	JobRules       bool
	Deprecated     bool
}

// DefaultValidationSettings enables every validator group.
func DefaultValidationSettings() ValidationSettings {
	return ValidationSettings{
		Schema:         true,
		AttributeTypes: true,
		AllowedValues:  true,
		JobRules:       true,
		Deprecated:     true,
	}
}

// Revisions reports the workspace index and validator settings revisions.
// They change whenever data that contributes to validation changes.
func (s *Store) Revisions() (uint64, uint64) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.indexRevision, s.settingsRevision
}

// SetValidationSettings replaces the enabled validator groups.
func (s *Store) SetValidationSettings(settings ValidationSettings) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.validation = settings
	s.settingsRevision++
}

func (s *Store) dropPathContexts() {
	for path := range s.pathContexts {
		delete(s.pathContexts, path)
	}
}

func NewStore() Store {
	return Store{
		files:        make(map[string]*Document),
		index:        make(map[string]*IndexedFile),
		validation:   DefaultValidationSettings(),
		pathContexts: make(map[string]cachedPathContext),
	}
}

func (s *Store) GetFile(path string) (*Document, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if file, ok := s.files[path]; ok {
		return file, nil
	}

	return nil, errors.New("file not found in store")
}

func (s *Store) AddFile(path string, content *Document) *Document {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.files[path] = content

	return s.files[path]
}

func (s *Store) RemoveFile(path string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.files, path)
	delete(s.pathContexts, path)
}

func (s *Store) Contains(path string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	_, ok := s.files[path]

	return ok
}

// Files returns a snapshot of the open documents. The map is a copy, but the
// documents in it are shared and must be accessed through their methods.
func (s *Store) Files() map[string]*Document {
	s.mu.RLock()
	defer s.mu.RUnlock()

	files := make(map[string]*Document, len(s.files))
	for path, file := range s.files {
		files[path] = file
	}

	return files
}
