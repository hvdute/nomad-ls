package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl-lang/reference"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"

	"github.com/loczek/nomad-ls/internal/languages"
	"github.com/loczek/nomad-ls/internal/scope"
)

const (
	// defaultVariableFilePattern matches the variable files that Nomad's
	// -var-file flag accepts by convention.
	defaultVariableFilePattern = "**/*.vars.hcl"

	// maxIndexedFiles bounds how many files a workspace index keeps.
	maxIndexedFiles = 5000

	// maxIndexedFileSize keeps large generated files out of the index.
	maxIndexedFileSize = 2 << 20
)

// IndexedFile is the cached metadata for a file found in a workspace folder.
// Only the metadata and the variable declarations are kept; file content is
// read again when it is needed.
type IndexedFile struct {
	Path    string
	Folder  string
	ModTime time.Time
	Size    int64
	// FromDocument is set when the entry was read from an open document
	// rather than from disk.
	FromDocument bool
	Language     languages.LanguageID

	// VariableTargets holds the var.* reference targets declared in a
	// variable file.
	VariableTargets reference.Targets
}

// SetWorkspaceFolders replaces the indexed workspace folders. It does not
// index them; call IndexWorkspace afterwards.
func (s *Store) SetWorkspaceFolders(folders []string) {
	seen := make(map[string]struct{}, len(folders))
	unique := make([]string, 0, len(folders))
	for _, folder := range folders {
		folder = filepath.Clean(folder)
		if folder == "" || folder == "." {
			continue
		}
		if _, ok := seen[folder]; ok {
			continue
		}
		seen[folder] = struct{}{}
		unique = append(unique, folder)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.folders = unique

	// Drop files that belong to folders which are no longer part of the
	// workspace, and update the folder of the remaining entries.
	for filePath, indexed := range s.index {
		folder := s.folderForLocked(filePath)
		if folder == "" {
			delete(s.index, filePath)
			continue
		}
		indexed.Folder = folder
	}

	s.indexRevision++
}

// AddWorkspaceFolder adds a folder to the workspace and reports whether it
// was not indexed before.
func (s *Store) AddWorkspaceFolder(folder string) bool {
	folder = filepath.Clean(folder)
	if folder == "" || folder == "." {
		return false
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for _, existing := range s.folders {
		if existing == folder {
			return false
		}
	}

	s.folders = append(s.folders, folder)
	s.indexRevision++

	return true
}

// RemoveWorkspaceFolder removes a folder together with its indexed files.
func (s *Store) RemoveWorkspaceFolder(folder string) {
	folder = filepath.Clean(folder)

	s.mu.Lock()
	defer s.mu.Unlock()

	folders := make([]string, 0, len(s.folders))
	for _, existing := range s.folders {
		if existing != folder {
			folders = append(folders, existing)
		}
	}
	s.folders = folders

	for filePath := range s.index {
		if isWithinFolder(filePath, folder) {
			delete(s.index, filePath)
		}
	}

	s.indexRevision++
}

// WorkspaceFolders returns a copy of the indexed workspace folders.
func (s *Store) WorkspaceFolders() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	folders := make([]string, len(s.folders))
	copy(folders, s.folders)

	return folders
}

// SetVariableFilePatterns sets the glob patterns which identify variable
// files. An empty slice restores the default.
func (s *Store) SetVariableFilePatterns(patterns []string) {
	valid := make([]string, 0, len(patterns))
	for _, pattern := range patterns {
		pattern = strings.TrimSpace(pattern)
		if pattern == "" {
			continue
		}
		valid = append(valid, pattern)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.variableFilePatterns = valid
	s.indexRevision++
}

// VariableFilePatterns returns the effective variable file patterns.
func (s *Store) VariableFilePatterns() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if len(s.variableFilePatterns) == 0 {
		return []string{defaultVariableFilePattern}
	}

	patterns := make([]string, len(s.variableFilePatterns))
	copy(patterns, s.variableFilePatterns)

	return patterns
}

// IndexWorkspace walks every workspace folder and indexes Nomad job and
// variable files. Unreadable files and folders are skipped.
func (s *Store) IndexWorkspace() (int, error) {
	folders := s.WorkspaceFolders()
	if len(folders) == 0 {
		return 0, nil
	}

	indexed := 0
	var errs []error

	for _, folder := range folders {
		err := filepath.WalkDir(folder, func(filePath string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				// A missing or unreadable folder is not fatal: the
				// workspace may be partly unavailable.
				return nil
			}
			if entry.IsDir() {
				if filePath != folder && skipIndexDir(entry.Name()) {
					return filepath.SkipDir
				}
				return nil
			}
			if !entry.Type().IsRegular() || !s.Indexable(filePath) {
				return nil
			}
			if err := s.IndexFile(filePath); err != nil {
				errs = append(errs, err)
			}
			indexed++
			if indexed >= maxIndexedFiles {
				return fs.SkipAll
			}

			return nil
		})
		if err != nil && !errors.Is(err, fs.SkipAll) {
			errs = append(errs, err)
		}
		if indexed >= maxIndexedFiles {
			break
		}
	}

	return indexed, errors.Join(errs...)
}

// Indexable reports whether a path has a supported Nomad file name, or
// matches one of the configured variable file patterns.
func (s *Store) Indexable(filePath string) bool {
	base := strings.ToLower(filepath.Base(filePath))
	if strings.HasSuffix(base, ".nomad") || strings.HasSuffix(base, ".nomad.hcl") {
		return true
	}

	return s.isVariableFile(filePath)
}

// IsVariableFile reports whether a path matches one of the configured
// variable file patterns. It does not require the file to exist.
func (s *Store) IsVariableFile(filePath string) bool {
	return s.isVariableFile(filePath)
}

// IndexFile refreshes the index entry for one file. An open document takes
// precedence over the file on disk, so that unsaved edits are visible to
// other documents. A file that no longer exists is removed from the index.
func (s *Store) IndexFile(filePath string) error {
	if document, err := s.GetFile(filePath); err == nil {
		src := document.Content()
		language := document.LanguageID()

		s.mu.Lock()
		defer s.mu.Unlock()

		s.index[filePath] = &IndexedFile{
			Path:            filePath,
			Folder:          s.folderForLocked(filePath),
			FromDocument:    true,
			Language:        language,
			VariableTargets: variableTargets(filePath, src),
		}
		s.indexRevision++

		return nil
	}

	info, err := os.Stat(filePath)
	if err != nil {
		s.RemoveIndexedFile(filePath)

		return fmt.Errorf("index %s: %w", filePath, err)
	}
	if !info.Mode().IsRegular() || info.Size() > maxIndexedFileSize || !s.Indexable(filePath) {
		s.RemoveIndexedFile(filePath)

		return nil
	}

	isVariable := s.isVariableFile(filePath)
	language, ok := languages.DetectFromSuffix(filePath)
	if !ok {
		if !isVariable {
			s.RemoveIndexedFile(filePath)

			return nil
		}
		language = languages.NomadVariable
	}

	var src []byte
	if isVariable {
		src, err = os.ReadFile(filePath)
		if err != nil {
			s.RemoveIndexedFile(filePath)

			return fmt.Errorf("read variable file %s: %w", filePath, err)
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	folder := s.folderForLocked(filePath)
	if folder == "" {
		return nil
	}

	// The file on disk has not changed since it was indexed, so the parsed
	// declarations are still valid.
	if cached, ok := s.index[filePath]; ok && !cached.FromDocument &&
		cached.ModTime.Equal(info.ModTime()) && cached.Size == info.Size() {
		return nil
	}

	s.index[filePath] = &IndexedFile{
		Path:            filePath,
		Folder:          folder,
		ModTime:         info.ModTime(),
		Size:            info.Size(),
		Language:        language,
		VariableTargets: variableTargets(filePath, src),
	}
	s.indexRevision++

	return nil
}

// RemoveIndexedFile drops a file from the index.
func (s *Store) RemoveIndexedFile(filePath string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.index[filePath]; ok {
		delete(s.index, filePath)
		s.indexRevision++
	}
}

// VariableTargets returns the var.* reference targets declared in the
// variable files of the workspace folder that contains fileName. Files
// outside every workspace folder see all indexed variable files.
func (s *Store) VariableTargets(fileName string) reference.Targets {
	s.mu.RLock()
	defer s.mu.RUnlock()

	folder := s.folderForLocked(fileName)

	matching := make([]*IndexedFile, 0, len(s.index))
	for _, indexed := range s.index {
		if len(indexed.VariableTargets) == 0 {
			continue
		}
		if folder != "" && indexed.Folder != folder {
			continue
		}
		matching = append(matching, indexed)
	}

	sort.Slice(matching, func(i, j int) bool {
		return matching[i].Path < matching[j].Path
	})

	var targets reference.Targets
	for _, indexed := range matching {
		targets = append(targets, indexed.VariableTargets...)
	}

	return targets
}

// IndexedFiles returns a copy of the index entries, ordered by path.
func (s *Store) IndexedFiles() []IndexedFile {
	s.mu.RLock()
	defer s.mu.RUnlock()

	files := make([]IndexedFile, 0, len(s.index))
	for _, indexed := range s.index {
		files = append(files, *indexed)
	}

	sort.Slice(files, func(i, j int) bool {
		return files[i].Path < files[j].Path
	})

	return files
}

func (s *Store) folderForLocked(filePath string) string {
	best := ""
	for _, folder := range s.folders {
		if !isWithinFolder(filePath, folder) {
			continue
		}
		if len(folder) > len(best) {
			best = folder
		}
	}

	return best
}

func (s *Store) isVariableFile(filePath string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.isVariableFileLocked(filePath)
}

func (s *Store) isVariableFileLocked(filePath string) bool {
	patterns := s.variableFilePatterns
	if len(patterns) == 0 {
		patterns = []string{defaultVariableFilePattern}
	}

	base := filepath.Base(filePath)
	for _, folder := range s.folders {
		if !isWithinFolder(filePath, folder) {
			continue
		}
		rel, err := filepath.Rel(folder, filePath)
		if err != nil {
			continue
		}
		if matchAnyPattern(patterns, filepath.ToSlash(rel), base) {
			return true
		}
	}

	return matchAnyPattern(patterns, filepath.ToSlash(filePath), base)
}

// isWithinFolder reports whether filePath is folder itself or inside it.
func isWithinFolder(filePath, folder string) bool {
	filePath = filepath.Clean(filePath)
	folder = filepath.Clean(folder)

	if filePath == folder {
		return true
	}

	rel, err := filepath.Rel(folder, filePath)
	if err != nil {
		return false
	}

	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func skipIndexDir(name string) bool {
	switch name {
	case ".git", ".hg", ".svn", "node_modules", ".terraform", "vendor":
		return true
	}

	return strings.HasPrefix(name, ".")
}

func matchAnyPattern(patterns []string, relPath, base string) bool {
	for _, pattern := range patterns {
		if matchPattern(pattern, relPath, base) {
			return true
		}
	}

	return false
}

// matchPattern supports the common glob forms of editor settings. A "**/"
// prefix matches a file with the remaining pattern at any depth; a pattern
// without a slash is matched against the base name; anything else is matched
// against the workspace-relative path.
func matchPattern(pattern, relPath, base string) bool {
	pattern = filepath.ToSlash(pattern)
	candidate := strings.TrimPrefix(pattern, "**/")
	if candidate != pattern || !strings.Contains(candidate, "/") {
		relPath = base
	}

	ok, err := path.Match(candidate, relPath)

	return err == nil && ok
}

// variableTargets parses a variable file and returns a reference target for
// every top-level attribute. Nomad's -var-file files declare input variables
// as plain attributes.
func variableTargets(filePath string, src []byte) reference.Targets {
	if len(src) == 0 {
		return nil
	}

	file, _ := hclsyntax.ParseConfig(src, filePath, hcl.InitialPos)
	if file == nil {
		return nil
	}

	body, ok := file.Body.(*hclsyntax.Body)
	if !ok {
		return nil
	}

	targets := make(reference.Targets, 0, len(body.Attributes))
	for name, attribute := range body.Attributes {
		rangeCopy := attribute.SrcRange
		defRange := attribute.NameRange

		targets = append(targets, reference.Target{
			Addr: lang.Address{
				lang.RootStep{Name: "var"},
				lang.AttrStep{Name: name},
			},
			ScopeId:     scope.VariableScope,
			RangePtr:    &rangeCopy,
			DefRangePtr: &defRange,
			Type:        cty.DynamicPseudoType,
			Name:        name,
			Description: lang.Markdown(fmt.Sprintf("Input variable declared in `%s`", filepath.Base(filePath))),
		})
	}

	return targets
}
