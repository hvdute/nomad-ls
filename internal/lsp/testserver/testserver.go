// Package testserver runs the nomad-ls server over an in-memory transport for
// protocol-level tests.
package testserver

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"sync"
	"testing"
	"time"

	"go.lsp.dev/jsonrpc2"
	"go.lsp.dev/protocol"

	"github.com/loczek/nomad-ls/internal/lsp"
)

// Notification is a notification received by the test client.
type Notification struct {
	Method string
	Params json.RawMessage
}

// Server is an in-process language server and client pair.
type Server struct {
	t       *testing.T
	conn    jsonrpc2.Conn
	service *lsp.Service

	mu            sync.Mutex
	notifications []Notification
	diagnostics   []protocol.PublishDiagnosticsParams
	diagnosticsCh chan protocol.PublishDiagnosticsParams
}

// Start starts a server on an in-memory pipe. The server is stopped when the
// test ends.
func Start(t *testing.T) *Server {
	t.Helper()

	clientConn, serverConn := net.Pipe()

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	insecure := &Server{
		t:             t,
		diagnosticsCh: make(chan protocol.PublishDiagnosticsParams, 32),
	}

	serverStream := jsonrpc2.NewStream(serverConn)
	serverRPC := jsonrpc2.NewConn(serverStream)
	insecure.service = lsp.New(serverRPC, *logger)

	serverRPC.Go(ctx, func(ctx context.Context, reply jsonrpc2.Replier, req jsonrpc2.Request) error {
		// Process notifications in order so that document state is updated
		// before the next request, and handle requests in a goroutine so
		// that server to client calls can be answered.
		if _, ok := req.(*jsonrpc2.Notification); ok {
			_, err := insecure.service.Handle(ctx, reply, req)
			return err
		}

		go func() {
			resp, err := insecure.service.Handle(ctx, reply, req)
			reply(ctx, resp, err)
		}()

		return nil
	})

	clientStream := jsonrpc2.NewStream(clientConn)
	insecure.conn = jsonrpc2.NewConn(clientStream)
	insecure.conn.Go(ctx, func(ctx context.Context, reply jsonrpc2.Replier, req jsonrpc2.Request) error {
		insecure.record(req)

		return reply(ctx, nil, nil)
	})

	t.Cleanup(func() {
		cancel()
		clientConn.Close()
		serverConn.Close()
	})

	return insecure
}

func (s *Server) record(req jsonrpc2.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()

	switch req.Method() {
	case protocol.MethodTextDocumentPublishDiagnostics:
		params := protocol.PublishDiagnosticsParams{}
		if err := json.Unmarshal(req.Params(), &params); err == nil {
			s.diagnostics = append(s.diagnostics, params)
			select {
			case s.diagnosticsCh <- params:
			default:
			}
		}
	}

	s.notifications = append(s.notifications, Notification{
		Method: req.Method(),
		Params: req.Params(),
	})
}

// Call sends a request and waits for the response.
func (s *Server) Call(ctx context.Context, method string, params, result interface{}) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	_, err := s.conn.Call(ctx, method, params, result)

	return err
}

// Notify sends a notification.
func (s *Server) Notify(ctx context.Context, method string, params interface{}) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	return s.conn.Notify(ctx, method, params)
}

// Initialize performs the initialize request and the initialized
// notification.
func (s *Server) Initialize(ctx context.Context, capabilities map[string]interface{}) (*lsp.InitializeResult, error) {
	params := map[string]interface{}{
		"processId":    nil,
		"capabilities": capabilities,
	}

	result := lsp.InitializeResult{}
	if err := s.Call(ctx, protocol.MethodInitialize, params, &result); err != nil {
		return nil, err
	}
	if err := s.Notify(ctx, protocol.MethodInitialized, nil); err != nil {
		return nil, err
	}

	return &result, nil
}

// DidOpen opens a document.
func (s *Server) DidOpen(ctx context.Context, documentURI protocol.DocumentURI, languageID, text string) error {
	return s.Notify(ctx, protocol.MethodTextDocumentDidOpen, protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{
			URI:        documentURI,
			LanguageID: protocol.LanguageIdentifier(languageID),
			Version:    1,
			Text:       text,
		},
	})
}

// DidChange replaces a document with new content.
func (s *Server) DidChange(ctx context.Context, documentURI protocol.DocumentURI, version int32, text string) error {
	return s.Notify(ctx, protocol.MethodTextDocumentDidChange, protocol.DidChangeTextDocumentParams{
		TextDocument: protocol.VersionedTextDocumentIdentifier{
			TextDocumentIdentifier: protocol.TextDocumentIdentifier{URI: documentURI},
			Version:                version,
		},
		ContentChanges: []protocol.TextDocumentContentChangeEvent{{Text: text}},
	})
}

// DidSave saves a document with its content.
func (s *Server) DidSave(ctx context.Context, documentURI protocol.DocumentURI, text string) error {
	return s.Notify(ctx, protocol.MethodTextDocumentDidSave, protocol.DidSaveTextDocumentParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
		Text:         text,
	})
}

// DidClose closes a document.
func (s *Server) DidClose(ctx context.Context, documentURI protocol.DocumentURI) error {
	return s.Notify(ctx, protocol.MethodTextDocumentDidClose, protocol.DidCloseTextDocumentParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
	})
}

// Shutdown requests a shutdown.
func (s *Server) Shutdown(ctx context.Context) error {
	return s.Call(ctx, protocol.MethodShutdown, nil, nil)
}

// Exit sends the exit notification.
func (s *Server) Exit(ctx context.Context) error {
	return s.Notify(ctx, protocol.MethodExit, nil)
}

// WaitForExit waits until the server has processed the exit notification.
func (s *Server) WaitForExit(timeout time.Duration) bool {
	select {
	case <-s.service.ExitChannel():
		return true
	case <-time.After(timeout):
		return false
	}
}

// ExitCode returns the server exit code. It is only meaningful after exit.
func (s *Server) ExitCode() int {
	return s.service.ExitCode()
}

// NextDiagnostics returns the next diagnostics notification.
func (s *Server) NextDiagnostics(timeout time.Duration) (protocol.PublishDiagnosticsParams, bool) {
	select {
	case params := <-s.diagnosticsCh:
		return params, true
	case <-time.After(timeout):
		return protocol.PublishDiagnosticsParams{}, false
	}
}

// Notifications returns a copy of every notification received so far.
func (s *Server) Notifications() []Notification {
	s.mu.Lock()
	defer s.mu.Unlock()

	notifications := make([]Notification, len(s.notifications))
	copy(notifications, s.notifications)

	return notifications
}

// Diagnostics returns a copy of every diagnostics notification received so
// far.
func (s *Server) Diagnostics() []protocol.PublishDiagnosticsParams {
	s.mu.Lock()
	defer s.mu.Unlock()

	diagnostics := make([]protocol.PublishDiagnosticsParams, len(s.diagnostics))
	copy(diagnostics, s.diagnostics)

	return diagnostics
}
