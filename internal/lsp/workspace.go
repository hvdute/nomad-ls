package lsp

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"

	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"
)

// workspaceFolderPaths returns the workspace folders of an initialize
// request. Older clients only send rootUri or rootPath, so those are used as
// a fallback.
func workspaceFolderPaths(raw rawInitializeParams) []string {
	var folders []string

	for _, folder := range raw.WorkspaceFolders {
		if folderPath, ok := uriPath(folder.URI); ok {
			folders = append(folders, folderPath)
		}
	}

	if len(folders) == 0 && raw.RootURI != nil {
		if rootPath, ok := uriPath(string(*raw.RootURI)); ok {
			folders = append(folders, rootPath)
		}
	}
	if len(folders) == 0 && raw.RootPath != "" {
		folders = append(folders, raw.RootPath)
	}

	return folders
}

// configureWorkspace applies the workspace folders and variable file
// settings from the initialize request. It does not index the folders.
func (s *Service) configureWorkspace(raw rawInitializeParams, current settings) {
	folders := workspaceFolderPaths(raw)
	if len(folders) > 0 {
		s.store.SetWorkspaceFolders(folders)
	}

	patterns := raw.VariableFiles
	if len(current.VariableFiles) > 0 {
		patterns = current.VariableFiles
	}
	if len(patterns) > 0 {
		s.store.SetVariableFilePatterns(patterns)
	}
}

// indexWorkspace indexes the workspace folders and refreshes the diagnostics
// of every open document afterwards. Variable declarations from indexed
// files become visible to the documents that reference them.
func (s *Service) indexWorkspace(ctx context.Context) {
	folders := s.store.WorkspaceFolders()
	if len(folders) == 0 {
		return
	}

	indexed, err := s.store.IndexWorkspace()
	if err != nil {
		s.logger.Warn("failed to index the workspace",
			slog.String("error", err.Error()),
		)
	}

	s.logger.Debug("indexed workspace",
		slog.Int("folders", len(folders)),
		slog.Int("files", indexed),
	)

	s.revalidateOpenDocuments(ctx)
}

// handleDidChangeWorkspaceFolders adds and removes workspace folders and
// re-indexes the remaining ones.
func (s *Service) handleDidChangeWorkspaceFolders(ctx context.Context, params *protocol.DidChangeWorkspaceFoldersParams) {
	for _, folder := range params.Event.Removed {
		if folderPath, ok := uriPath(folder.URI); ok {
			s.store.RemoveWorkspaceFolder(folderPath)
		}
	}
	for _, folder := range params.Event.Added {
		if folderPath, ok := uriPath(folder.URI); ok {
			s.store.AddWorkspaceFolder(folderPath)
		}
	}

	s.indexWorkspace(ctx)
}

// handleDidChangeWatchedFiles refreshes index entries for changed files. A
// changed variable file makes the diagnostics of the open documents stale.
func (s *Service) handleDidChangeWatchedFiles(ctx context.Context, params *protocol.DidChangeWatchedFilesParams) {
	revalidate := false

	for _, change := range params.Changes {
		if change == nil {
			continue
		}

		fileName, ok := uriPath(string(change.URI))
		if !ok {
			continue
		}

		if s.store.IsVariableFile(fileName) {
			revalidate = true
		}

		switch change.Type {
		case protocol.FileChangeTypeDeleted:
			s.store.RemoveIndexedFile(fileName)
		case protocol.FileChangeTypeCreated, protocol.FileChangeTypeChanged:
			if err := s.store.IndexFile(fileName); err != nil && !errors.Is(err, os.ErrNotExist) {
				s.logger.Debug("failed to index a changed file",
					slog.String("file", fileName),
					slog.String("error", err.Error()),
				)
			}
		}
	}

	if revalidate {
		s.revalidateOpenDocuments(ctx)
	}
}

// revalidateOpenDocuments validates every open document again and publishes
// the result. It is used after the workspace index changes.
func (s *Service) revalidateOpenDocuments(ctx context.Context) {
	for fileName, file := range s.store.Files() {
		diags, err := s.validateDocument(ctx, fileName, file, nil)
		if err != nil {
			s.logger.Debug("failed to revalidate document",
				slog.String("file", fileName),
				slog.String("error", err.Error()),
			)
			continue
		}

		s.publishDiagnostics(documentURI(fileName), uint32(file.GetVersion()), diags)
	}
}

// revalidateOtherDocuments schedules validation for every open document
// except the one that changed.
func (s *Service) revalidateOtherDocuments(exceptFileName string) {
	for fileName, file := range s.store.Files() {
		if fileName == exceptFileName {
			continue
		}

		s.scheduleValidation(documentURI(fileName), fileName, uint32(file.GetVersion()))
	}
}

// refreshVariableIndex updates the index entry of a variable file from its
// open document and returns whether the file is a variable file.
func (s *Service) refreshVariableIndex(fileName string) bool {
	if !s.store.IsVariableFile(fileName) {
		return false
	}

	if err := s.store.IndexFile(fileName); err != nil {
		s.logger.Debug("failed to refresh variable file index",
			slog.String("file", fileName),
			slog.String("error", err.Error()),
		)
	}

	return true
}

// uriPath converts a file URI to a file system path. Non-file URIs, such as
// untitled or notebook documents, are ignored so that they cannot panic a
// handler.
func uriPath(value string) (string, bool) {
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme != "file" {
		return "", false
	}

	return protocol.DocumentURI(value).Filename(), true
}

func documentURI(fileName string) protocol.DocumentURI {
	// The store keys documents by file path, which is absolute for files
	// opened through the protocol. A relative path is made absolute so the
	// client can resolve the URI.
	absolute, err := filepath.Abs(fileName)
	if err == nil {
		fileName = absolute
	}

	return protocol.DocumentURI(uri.File(fileName))
}
