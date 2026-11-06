package lsp

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"go.lsp.dev/jsonrpc2"
	"go.lsp.dev/protocol"

	"github.com/loczek/nomad-ls/internal/config"
	"github.com/loczek/nomad-ls/internal/hcl2lsp"
	"github.com/loczek/nomad-ls/internal/store"
)

// Service is the language server. One Service serves one client connection.
type Service struct {
	con    jsonrpc2.Conn
	store  store.Store
	logger slog.Logger

	// debounce controls the didChange validation delay.
	debounce time.Duration

	timerMu sync.Mutex
	timers  map[protocol.DocumentURI]*time.Timer

	mu                sync.RWMutex
	client            clientCapabilities
	settings          config.Config
	lastDiagnostics   map[protocol.DocumentURI]string
	validations       map[string]cachedValidation
	shutdownRequested bool
	exitCode          int
	exited            chan struct{}
}

// New creates a server for the given connection. con may be nil in tests that
// do not inspect notifications.
func New(con jsonrpc2.Conn, logger slog.Logger) *Service {
	return &Service{
		con:             con,
		store:           store.NewStore(),
		logger:          logger,
		settings:        config.Default(),
		debounce:        config.DefaultDebounce,
		timers:          make(map[protocol.DocumentURI]*time.Timer),
		lastDiagnostics: make(map[protocol.DocumentURI]string),
		validations:     make(map[string]cachedValidation),
		exited:          make(chan struct{}),
	}
}

// cachedValidation is a validation result and the revisions it was produced
// from. A result is only reused while the document, the workspace index, and
// the validator settings are unchanged.
type cachedValidation struct {
	documentRevision   uint64
	referencesRevision uint64
	indexRevision      uint64
	settingsRevision   uint64
	diagnostics        []protocol.Diagnostic
}

// ExitChannel is closed when the client sends the exit notification.
func (s *Service) ExitChannel() <-chan struct{} {
	return s.exited
}

// ExitCode reports the process exit code implied by the shutdown/exit
// sequence. It must only be read after ExitChannel is closed.
func (s *Service) ExitCode() int {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.exitCode
}

func (s *Service) Handle(ctx context.Context, reply jsonrpc2.Replier, req jsonrpc2.Request) (any, error) {
	switch req.Method() {
	case protocol.MethodInitialize:
		return s.handleInitialize(ctx, req.Params())
	case protocol.MethodInitialized:
		// The initialized notification carries no result. Replying to a
		// notification, or returning an error for it, breaks the client.
		s.logger.Debug("client initialized")
		go s.registerWatchedFiles(ctx)
		go func() {
			// Pulling the settings first makes the variable file patterns
			// available to the workspace index.
			s.pullConfiguration(ctx)
			s.indexWorkspace(ctx)
		}()
		return nil, nil
	case protocol.MethodShutdown:
		return nil, s.handleShutdown()
	case protocol.MethodExit:
		s.handleExit()
		return nil, nil
	case protocol.MethodTextDocumentHover:
		params := protocol.HoverParams{}
		err := json.Unmarshal(req.Params(), &params)
		if err != nil {
			return nil, err
		}

		return s.HandleTextDocumentHover(ctx, &params)
	case protocol.MethodTextDocumentSignatureHelp:
		params := protocol.SignatureHelpParams{}
		err := json.Unmarshal(req.Params(), &params)
		if err != nil {
			return nil, err
		}

		return s.HandleTextDocumentSignatureHelp(ctx, &params)
	case protocol.MethodCompletionItemResolve:
		params := protocol.CompletionItem{}
		err := json.Unmarshal(req.Params(), &params)
		if err != nil {
			return nil, err
		}

		return s.HandleCompletionItemResolve(ctx, &params)
	case protocol.MethodTextDocumentCompletion:
		params := protocol.CompletionParams{}
		err := json.Unmarshal(req.Params(), &params)
		if err != nil {
			return nil, err
		}

		return s.HandleTextDocumentCompletion(ctx, &params)
	case protocol.MethodWorkspaceDidChangeConfiguration:
		params := protocol.DidChangeConfigurationParams{}
		if err := json.Unmarshal(req.Params(), &params); err != nil {
			s.logNotificationError(protocol.MethodWorkspaceDidChangeConfiguration, "", err)
			return nil, nil
		}

		// The handler calls back into the client, so it must not block the
		// connection's read loop.
		go s.handleDidChangeConfiguration(ctx, &params)

		return nil, nil
	case protocol.MethodWorkspaceDidChangeWorkspaceFolders:
		params := protocol.DidChangeWorkspaceFoldersParams{}
		if err := json.Unmarshal(req.Params(), &params); err != nil {
			s.logNotificationError(protocol.MethodWorkspaceDidChangeWorkspaceFolders, "", err)
			return nil, nil
		}

		s.handleDidChangeWorkspaceFolders(ctx, &params)

		return nil, nil
	case protocol.MethodWorkspaceDidChangeWatchedFiles:
		params := protocol.DidChangeWatchedFilesParams{}
		if err := json.Unmarshal(req.Params(), &params); err != nil {
			s.logNotificationError(protocol.MethodWorkspaceDidChangeWatchedFiles, "", err)
			return nil, nil
		}

		s.handleDidChangeWatchedFiles(ctx, &params)

		return nil, nil
	case protocol.MethodTextDocumentDidOpen:
		params := protocol.DidOpenTextDocumentParams{}
		err := json.Unmarshal(req.Params(), &params)
		if err != nil {
			return nil, err
		}

		diags, err := s.HandleTextDocumentDidOpen(ctx, &params)
		if err != nil {
			s.logNotificationError(protocol.MethodTextDocumentDidOpen, params.TextDocument.URI, err)
		}

		if diags != nil {
			s.publishDiagnostics(params.TextDocument.URI, uint32(params.TextDocument.Version), *diags)
		}

		return nil, nil
	case protocol.MethodTextDocumentDidChange:
		params, changes, err := parseDidChangeParams(req.Params())
		if err != nil {
			s.logNotificationError(protocol.MethodTextDocumentDidChange, "", err)
			return nil, nil
		}

		fileName, file, _, err := s.applyTextDocumentChange(&params.TextDocument, changes)
		if err != nil {
			s.logNotificationError(protocol.MethodTextDocumentDidChange, params.TextDocument.URI, err)
			return nil, nil
		}
		if file != nil {
			s.scheduleValidation(params.TextDocument.URI, fileName, uint32(params.TextDocument.Version))
		}

		return nil, nil
	case protocol.MethodTextDocumentDidSave:
		params := protocol.DidSaveTextDocumentParams{}
		err := json.Unmarshal(req.Params(), &params)
		if err != nil {
			return nil, err
		}

		diags, err := s.HandleTextDocumentDidSave(ctx, &params)
		if err != nil {
			s.logNotificationError(protocol.MethodTextDocumentDidSave, params.TextDocument.URI, err)
			return nil, nil
		}

		version := uint32(0)
		if file, ok := s.storeDocument(hcl2lsp.FileName(params.TextDocument)); ok {
			version = uint32(file.GetVersion())
		}
		s.publishDiagnostics(params.TextDocument.URI, version, *diags)

		return nil, nil
	case protocol.MethodTextDocumentDidClose:
		params := protocol.DidCloseTextDocumentParams{}
		err := json.Unmarshal(req.Params(), &params)
		if err != nil {
			return nil, err
		}

		err = s.HandleTextDocumentDidClose(ctx, &params)
		if err != nil {
			s.logNotificationError(protocol.MethodTextDocumentDidClose, params.TextDocument.URI, err)
		}
		s.cancelScheduledValidation(params.TextDocument.URI)
		s.forgetDiagnostics(params.TextDocument.URI)
		// Publishing an empty list tells the client to clear the problems
		// shown for the closed document.
		s.publishDiagnostics(params.TextDocument.URI, 0, nil)

		return nil, nil
	case methodTextDocumentInlayHint:
		params := inlayHintParams{}
		err := json.Unmarshal(req.Params(), &params)
		if err != nil {
			return nil, err
		}

		return s.HandleTextDocumentInlayHint(ctx, &params)
	case methodTextDocumentSelectionRange:
		params := protocol.SelectionRangeParams{}
		err := json.Unmarshal(req.Params(), &params)
		if err != nil {
			return nil, err
		}

		return s.HandleTextDocumentSelectionRange(ctx, &params)
	case protocol.MethodTextDocumentCodeAction:
		params := protocol.CodeActionParams{}
		err := json.Unmarshal(req.Params(), &params)
		if err != nil {
			return nil, err
		}

		return s.HandleTextDocumentCodeAction(ctx, &params)
	case protocol.MethodTextDocumentDefinition:
		params := protocol.DefinitionParams{}
		err := json.Unmarshal(req.Params(), &params)
		if err != nil {
			return nil, err
		}

		return s.HandleTextDocumentDefinition(ctx, &params)
	case protocol.MethodTextDocumentReferences:
		params := protocol.ReferenceParams{}
		err := json.Unmarshal(req.Params(), &params)
		if err != nil {
			return nil, err
		}

		return s.HandleTextDocumentReferences(ctx, &params)
	case protocol.MethodTextDocumentPrepareRename:
		params := protocol.PrepareRenameParams{}
		err := json.Unmarshal(req.Params(), &params)
		if err != nil {
			return nil, err
		}

		return s.HandleTextDocumentPrepareRename(ctx, &params)
	case protocol.MethodTextDocumentRename:
		params := protocol.RenameParams{}
		err := json.Unmarshal(req.Params(), &params)
		if err != nil {
			return nil, err
		}

		return s.HandleTextDocumentRename(ctx, &params)
	case protocol.MethodTextDocumentDocumentSymbol:
		params := protocol.DocumentSymbolParams{}
		err := json.Unmarshal(req.Params(), &params)
		if err != nil {
			return nil, err
		}

		return s.HandleTextDocumentDocumentSymbol(ctx, &params)
	case methodTextDocumentDiagnostic:
		params := documentDiagnosticParams{}
		err := json.Unmarshal(req.Params(), &params)
		if err != nil {
			return nil, err
		}

		return s.HandleTextDocumentDiagnostic(ctx, &params)
	case methodSemanticTokensFull:
		params := protocol.SemanticTokensParams{}
		err := json.Unmarshal(req.Params(), &params)
		if err != nil {
			return nil, err
		}

		return s.HandleTextDocumentSemanticTokensFull(ctx, &params)
	case protocol.MethodTextDocumentDocumentLink:
		params := protocol.DocumentLinkParams{}
		err := json.Unmarshal(req.Params(), &params)
		if err != nil {
			return nil, err
		}

		return s.HandleTextDocumentDocumentLink(ctx, &params)
	case protocol.MethodTextDocumentCodeLens:
		params := protocol.CodeLensParams{}
		err := json.Unmarshal(req.Params(), &params)
		if err != nil {
			return nil, err
		}

		return s.HandleTextDocumentCodeLens(ctx, &params)
	case protocol.MethodWorkspaceExecuteCommand:
		params := protocol.ExecuteCommandParams{}
		err := json.Unmarshal(req.Params(), &params)
		if err != nil {
			return nil, err
		}

		return s.HandleWorkspaceExecuteCommand(ctx, &params)
	case protocol.MethodTextDocumentFoldingRange:
		params := protocol.FoldingRangeParams{}
		err := json.Unmarshal(req.Params(), &params)
		if err != nil {
			return nil, err
		}

		return s.HandleTextDocumentFoldingRange(ctx, &params)
	case protocol.MethodTextDocumentRangeFormatting:
		params := protocol.DocumentRangeFormattingParams{}
		err := json.Unmarshal(req.Params(), &params)
		if err != nil {
			return nil, err
		}

		return s.HandleTextDocumentRangeFormatting(ctx, &params)
	case protocol.MethodTextDocumentOnTypeFormatting:
		params := protocol.DocumentOnTypeFormattingParams{}
		err := json.Unmarshal(req.Params(), &params)
		if err != nil {
			return nil, err
		}

		return s.HandleTextDocumentOnTypeFormatting(ctx, &params)
	case protocol.MethodTextDocumentFormatting:
		params := protocol.DocumentFormattingParams{}

		err := json.Unmarshal(req.Params(), &params)
		if err != nil {
			return nil, err
		}

		return s.HandleTextDocumentFormatting(ctx, &params)
	default:
		// Notifications never carry a response. Unknown ones must be
		// ignored so that a compliant client is not disconnected.
		if _, ok := req.(*jsonrpc2.Notification); ok {
			s.logger.Debug("ignoring unknown notification", slog.String("method", req.Method()))
			return nil, nil
		}

		return nil, fmt.Errorf("method not found: %s", req.Method())
	}
}

// logNotificationError records a failed notification. A notification has no
// response, and jsonrpc2 closes the connection when a handler returns an
// error, so the failure must only be logged and never propagated.
func (s *Service) logNotificationError(method string, uri protocol.DocumentURI, err error) {
	s.logger.Warn("failed to handle notification",
		slog.String("method", method),
		slog.String("uri", string(uri)),
		slog.String("error", err.Error()),
	)
}

// handleInitialize parses the initialize request, which carries both the
// protocol parameters and the client capabilities that gate optional
// features.
func (s *Service) handleInitialize(ctx context.Context, rawParams []byte) (any, error) {
	params := protocol.InitializedParams{}
	if err := json.Unmarshal(rawParams, &params); err != nil {
		return nil, err
	}

	raw := rawInitializeParams{}
	if len(rawParams) > 0 {
		if err := json.Unmarshal(rawParams, &raw); err != nil {
			return nil, err
		}
	}

	s.mu.Lock()
	s.client = parseClientCapabilities(&raw)
	s.mu.Unlock()

	settings, warnings := config.Parse(raw.InitializationOptions)
	s.applyConfig(settings, warnings)
	s.configureWorkspace(raw)

	return s.HandleInitialize(ctx, &params)
}

// handleShutdown prepares the server for exit. The process must not stop
// until the client sends the exit notification.
func (s *Service) handleShutdown() error {
	s.mu.Lock()
	s.shutdownRequested = true
	s.mu.Unlock()

	s.cancelAllValidations()

	return nil
}

// handleExit terminates the server. A clean shutdown before exit yields the
// zero exit code; an exit without shutdown is an error, as the specification
// requires.
func (s *Service) handleExit() {
	s.mu.Lock()
	if !s.shutdownRequested {
		s.exitCode = 1
	}
	select {
	case <-s.exited:
	default:
		close(s.exited)
	}
	s.mu.Unlock()

	s.cancelAllValidations()
}

// publishDiagnostics sends diagnostics to the client. A nil slice is sent as
// an empty list so that the client clears the previous diagnostics.
func (s *Service) publishDiagnostics(uri protocol.DocumentURI, version uint32, diags []protocol.Diagnostic) {
	if s.con == nil {
		return
	}
	if diags == nil {
		diags = make([]protocol.Diagnostic, 0)
	}

	if s.pullDiagnosticsEnabled() {
		s.refreshDiagnostics(uri, diags)
		return
	}

	err := s.con.Notify(context.Background(), protocol.MethodTextDocumentPublishDiagnostics, protocol.PublishDiagnosticsParams{
		URI:         uri,
		Version:     version,
		Diagnostics: diags,
	})
	if err != nil {
		s.logger.Error("failed to publish diagnostics", slog.String("error", err.Error()))
	}
}

// scheduleValidation validates the document after the debounce delay. A newer
// change cancels the pending validation.
func (s *Service) scheduleValidation(uri protocol.DocumentURI, fileName string, version uint32) {
	s.timerMu.Lock()
	if timer, ok := s.timers[uri]; ok {
		timer.Stop()
	}

	s.timers[uri] = time.AfterFunc(s.debounceDuration(), func() {
		s.timerMu.Lock()
		delete(s.timers, uri)
		s.timerMu.Unlock()

		file, err := s.store.GetFile(fileName)
		if err != nil {
			return
		}

		// A newer edit has already been stored, so this run is stale.
		if uint32(file.GetVersion()) != version {
			return
		}

		diags, err := s.validateDocument(context.Background(), fileName, file, nil)
		if err != nil {
			s.logger.Error("failed to validate document",
				slog.String("file", fileName),
				slog.String("error", err.Error()),
			)
			return
		}

		s.publishDiagnostics(uri, version, diags)
	})
	s.timerMu.Unlock()
}

func (s *Service) cancelScheduledValidation(uri protocol.DocumentURI) {
	s.timerMu.Lock()
	defer s.timerMu.Unlock()

	if timer, ok := s.timers[uri]; ok {
		timer.Stop()
		delete(s.timers, uri)
	}
}

func (s *Service) cancelAllValidations() {
	s.timerMu.Lock()
	defer s.timerMu.Unlock()

	for uri, timer := range s.timers {
		timer.Stop()
		delete(s.timers, uri)
	}
}

func (s *Service) storeDocument(fileName string) (*store.Document, bool) {
	file, err := s.store.GetFile(fileName)
	if err != nil {
		return nil, false
	}

	return file, true
}

// registerWatchedFiles asks the client to send change notifications for job
// files. Document indexing and reloading are handled by the workspace support.
func (s *Service) registerWatchedFiles(ctx context.Context) {
	s.mu.RLock()
	enabled := s.client.watchedFiles
	s.mu.RUnlock()

	if !enabled || s.con == nil {
		return
	}

	params := protocol.RegistrationParams{
		Registrations: []protocol.Registration{{
			ID:     "nomad-ls-watched-files",
			Method: protocol.MethodWorkspaceDidChangeWatchedFiles,
			RegisterOptions: protocol.DidChangeWatchedFilesRegistrationOptions{
				Watchers: []protocol.FileSystemWatcher{
					{GlobPattern: "**/*.nomad*"},
					{GlobPattern: "**/*.vars.hcl"},
				},
			},
		}},
	}

	var result interface{}
	if _, err := s.con.Call(ctx, protocol.MethodClientRegisterCapability, params, &result); err != nil {
		s.logger.Debug("failed to register file watchers", slog.String("error", err.Error()))
	}
}
