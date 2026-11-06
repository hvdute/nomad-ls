package store

import (
	"sync"

	"github.com/hashicorp/hcl-lang/decoder"
	"github.com/hashicorp/hcl-lang/reference"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/loczek/nomad-ls/internal/languages"
	"github.com/loczek/nomad-ls/internal/references"
)

// Document represents a open file in memory
type Document struct {
	HCLFile *hcl.File

	RefTargets reference.Targets
	RefOrigins reference.Origins

	Language languages.LanguageID
	Version  int32

	// revision changes whenever the parsed content or the version changes.
	// referencesRevision changes whenever the collected references change.
	// Both are used to invalidate derived data.
	revision           uint64
	referencesRevision uint64

	src []byte

	mu sync.RWMutex
}

func NewDocument(language languages.LanguageID) *Document {
	return &Document{
		HCLFile:    &hcl.File{},
		RefTargets: make(reference.Targets, 0),
		RefOrigins: make(reference.Origins, 0),
		Language:   language,
	}
}

// HCL returns the parsed file. The returned pointer must not be modified.
func (f *Document) HCL() *hcl.File {
	f.mu.RLock()
	defer f.mu.RUnlock()

	return f.HCLFile
}

func (f *Document) LanguageID() languages.LanguageID {
	f.mu.RLock()
	defer f.mu.RUnlock()

	return f.Language
}

func (f *Document) SetVersion(version int32) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.Version = version
	f.revision++
}

// Revision reports the current revision of the parsed document. It changes on
// every content or version update.
func (f *Document) Revision() uint64 {
	f.mu.RLock()
	defer f.mu.RUnlock()

	return f.revision
}

// ReferencesRevision reports the revision of the collected references. It
// changes whenever the references are updated.
func (f *Document) ReferencesRevision() uint64 {
	f.mu.RLock()
	defer f.mu.RUnlock()

	return f.referencesRevision
}

func (f *Document) GetVersion() int32 {
	f.mu.RLock()
	defer f.mu.RUnlock()

	return f.Version
}

// References returns the current reference targets and origins. The returned
// slices must not be modified.
func (f *Document) References() (reference.Targets, reference.Origins) {
	f.mu.RLock()
	defer f.mu.RUnlock()

	return f.RefTargets, f.RefOrigins
}

func (f *Document) ParseHCL(src []byte, filename string) (*hcl.File, hcl.Diagnostics) {
	file, diags := hclsyntax.ParseConfig(src, filename, hcl.InitialPos)

	f.mu.Lock()
	f.HCLFile = file
	f.src = src
	f.revision++
	f.mu.Unlock()

	return file, diags
}

func (f *Document) UpdateHCL(src []byte, filename string) (*hcl.File, hcl.Diagnostics) {
	file, diags := hclsyntax.ParseConfig(src, filename, hcl.InitialPos)

	f.mu.Lock()
	f.HCLFile = file
	f.src = src
	f.revision++
	f.mu.Unlock()

	return file, diags
}

// Content returns a copy of the current document content.
func (f *Document) Content() []byte {
	f.mu.RLock()
	defer f.mu.RUnlock()

	if f.src == nil {
		return nil
	}

	src := make([]byte, len(f.src))
	copy(src, f.src)

	return src
}

// UpdateContent replaces the document content with the result of update and
// parses it. The whole read-modify-write is atomic with respect to other
// document updates, which keeps incremental changes from losing edits.
func (f *Document) UpdateContent(filename string, update func(src []byte) []byte) (*hcl.File, hcl.Diagnostics) {
	f.mu.Lock()
	defer f.mu.Unlock()

	src := update(f.src)
	file, diags := hclsyntax.ParseConfig(src, filename, hcl.InitialPos)

	f.HCLFile = file
	f.src = src
	f.revision++

	return file, diags
}

func (f *Document) UpdateReferences(pathDecoder *decoder.PathDecoder, fileName string) error {
	targets, err := pathDecoder.CollectReferenceTargets()
	if err != nil {
		return err
	}

	targets = append(targets, references.CommonBuiltinReferences()...)
	targets = append(targets, references.FileReferences(f.HCL())...)

	origins, err := pathDecoder.CollectReferenceOrigins()
	if err != nil {
		return err
	}

	f.mu.Lock()
	f.RefTargets = targets
	f.RefOrigins = origins
	f.referencesRevision++
	f.mu.Unlock()

	return nil
}
