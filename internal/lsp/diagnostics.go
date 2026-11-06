package lsp

import (
	"context"
	"fmt"
	"strconv"

	"go.lsp.dev/protocol"

	"github.com/loczek/nomad-ls/internal/config"
	"github.com/loczek/nomad-ls/internal/hcl2lsp"
)

// Pull diagnostics methods are not part of the protocol package version used
// by this server.
const (
	methodTextDocumentDiagnostic     = "textDocument/diagnostic"
	methodWorkspaceDiagnosticRefresh = "workspace/diagnostic/refresh"
	diagnosticsModePush              = config.ModePush
	diagnosticsModePull              = config.ModePull
)

// diagnosticOptions is the pull diagnostics capability.
type diagnosticOptions struct {
	Identifier            string `json:"identifier,omitempty"`
	InterFileDependencies bool   `json:"interFileDependencies"`
	WorkspaceDiagnostics  bool   `json:"workspaceDiagnostics"`
}

type documentDiagnosticParams struct {
	TextDocument     protocol.TextDocumentIdentifier `json:"textDocument"`
	Identifier       string                          `json:"identifier,omitempty"`
	PreviousResultID string                          `json:"previousResultId,omitempty"`
}

// fullDocumentDiagnosticReport is a complete diagnostic report.
type fullDocumentDiagnosticReport struct {
	Kind     string                `json:"kind"`
	ResultID string                `json:"resultId,omitempty"`
	Items    []protocol.Diagnostic `json:"items"`
}

// unchangedDocumentDiagnosticReport tells the client that its previous
// diagnostics are still valid.
type unchangedDocumentDiagnosticReport struct {
	Kind     string `json:"kind"`
	ResultID string `json:"resultId"`
}

// HandleTextDocumentDiagnostic implements the pull diagnostics request.
func (s *Service) HandleTextDocumentDiagnostic(ctx context.Context, params *documentDiagnosticParams) (any, error) {
	fileName := hcl2lsp.FileName(params.TextDocument)

	file, err := s.store.GetFile(fileName)
	if err != nil {
		return nil, err
	}

	resultID := strconv.FormatInt(int64(file.GetVersion()), 10)
	if params.PreviousResultID != "" && params.PreviousResultID == resultID {
		return unchangedDocumentDiagnosticReport{
			Kind:     "unchanged",
			ResultID: resultID,
		}, nil
	}

	diags, err := s.validateDocument(ctx, fileName, file, nil)
	if err != nil {
		return nil, err
	}
	if diags == nil {
		diags = make([]protocol.Diagnostic, 0)
	}

	return fullDocumentDiagnosticReport{
		Kind:     "full",
		ResultID: resultID,
		Items:    diags,
	}, nil
}

// pullDiagnosticsEnabled reports whether diagnostics are delivered through
// the pull model. Pull is used when the client supports it and the mode is
// not explicitly set to push. An explicit pull mode falls back to push when
// the client cannot pull.
func (s *Service) pullDiagnosticsEnabled() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if !s.client.pullDiagnostics {
		return false
	}

	return s.settings.Diagnostics.Mode != config.ModePush
}

// refreshDiagnostics tells a pull client that its diagnostics may be stale.
// Unchanged diagnostics do not trigger a refresh.
func (s *Service) refreshDiagnostics(uri protocol.DocumentURI, diags []protocol.Diagnostic) {
	if s.con == nil {
		return
	}

	key := fmt.Sprintf("%v", diags)

	s.mu.Lock()
	if s.lastDiagnostics == nil {
		s.lastDiagnostics = make(map[protocol.DocumentURI]string)
	}
	if s.lastDiagnostics[uri] == key {
		s.mu.Unlock()
		return
	}
	s.lastDiagnostics[uri] = key
	s.mu.Unlock()

	if err := s.con.Notify(context.Background(), methodWorkspaceDiagnosticRefresh, nil); err != nil {
		s.logger.Error("failed to request a diagnostic refresh", "error", err)
	}
}

// forgetDiagnostics drops the cached diagnostics of a closed document and
// asks pull clients to refresh them.
func (s *Service) forgetDiagnostics(uri protocol.DocumentURI) {
	s.mu.Lock()
	delete(s.lastDiagnostics, uri)
	s.mu.Unlock()
}
