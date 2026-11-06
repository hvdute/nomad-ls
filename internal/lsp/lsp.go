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

	"github.com/loczek/nomad-ls/internal/hcl2lsp"
	"github.com/loczek/nomad-ls/internal/store"
)

// defaultDebounce is how long didChange waits before validating a document.
// It keeps a large file from being validated on every keystroke.
const defaultDebounce = 200 * time.Millisecond

type Service struct {
	con    jsonrpc2.Conn
	store  store.Store
	logger slog.Logger

	// debounce controls the didChange validation delay.
	debounce time.Duration

	timerMu sync.Mutex
	timers  map[protocol.DocumentURI]*time.Timer
}

func New(con jsonrpc2.Conn, logger slog.Logger) *Service {
	return &Service{
		con:      con,
		store:    store.NewStore(),
		logger:   logger,
		debounce: defaultDebounce,
		timers:   make(map[protocol.DocumentURI]*time.Timer),
	}
}

func (s *Service) Handle(ctx context.Context, reply jsonrpc2.Replier, req jsonrpc2.Request) (any, error) {
	switch req.Method() {
	case protocol.MethodInitialize:
		params := protocol.InitializedParams{}
		err := json.Unmarshal(req.Params(), &params)
		if err != nil {
			return nil, err
		}

		return s.HandleInitialize(ctx, &params)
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
	case protocol.MethodTextDocumentCompletion:
		params := protocol.CompletionParams{}
		err := json.Unmarshal(req.Params(), &params)
		if err != nil {
			return nil, err
		}

		return s.HandleTextDocumentCompletion(ctx, &params)
	case protocol.MethodTextDocumentDidOpen:
		params := protocol.DidOpenTextDocumentParams{}
		err := json.Unmarshal(req.Params(), &params)
		if err != nil {
			return nil, err
		}

		diags, err := s.HandleTextDocumentDidOpen(ctx, &params)

		if diags != nil {
			s.publishDiagnostics(params.TextDocument.URI, uint32(params.TextDocument.Version), *diags)
		}

		return nil, err
	case protocol.MethodTextDocumentDidChange:
		params := protocol.DidChangeTextDocumentParams{}
		err := json.Unmarshal(req.Params(), &params)
		if err != nil {
			return nil, err
		}

		fileName, file, _, err := s.applyTextDocumentChange(&params)
		if err != nil {
			return nil, err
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
			return nil, err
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
		s.cancelScheduledValidation(params.TextDocument.URI)
		// Publishing an empty list tells the client to clear the problems
		// shown for the closed document.
		s.publishDiagnostics(params.TextDocument.URI, 0, nil)

		return nil, err
	case protocol.MethodTextDocumentFormatting:
		params := protocol.DocumentFormattingParams{}

		err := json.Unmarshal(req.Params(), &params)
		if err != nil {
			return nil, err
		}

		return s.HandleTextDocumentFormatting(ctx, &params)
	case protocol.MethodShutdown:
		ctx.Done()
		return nil, nil
	default:
		return nil, fmt.Errorf("Received unimplementhed method: %s", req.Method())
	}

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

	s.timers[uri] = time.AfterFunc(s.debounce, func() {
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

func (s *Service) storeDocument(fileName string) (*store.Document, bool) {
	file, err := s.store.GetFile(fileName)
	if err != nil {
		return nil, false
	}

	return file, true
}
