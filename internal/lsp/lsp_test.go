package lsp

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"go.lsp.dev/jsonrpc2"
	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"
)

const (
	LOKI_NOMAD_FILE_PATH              = "./testdata/loki.nomad.hcl"
	GENERIC_NOMAD_FILE_PATH           = "./testdata/generic.nomad.hcl"
	INVALID_ATTRIBUTE_NOMAD_FILE_PATH = "./testdata/invalid_attribute.nomad.hcl"
	DOCKER_LOGGING_NOMAD_FILE_PATH    = "./testdata/docker_logging.nomad.hcl"
)

func TestServiceBlockHoverInformation(t *testing.T) {
	tests := []struct {
		name           string
		filePath       string
		pos            protocol.Position
		expectedPrefix string
	}{
		{
			name:           "loki nomad file",
			filePath:       LOKI_NOMAD_FILE_PATH,
			pos:            protocol.Position{Line: 28, Character: 5},
			expectedPrefix: "Specifies integrations with Noma",
		},
		{
			name:           "generic nomad file",
			filePath:       GENERIC_NOMAD_FILE_PATH,
			pos:            protocol.Position{Line: 0, Character: 5},
			expectedPrefix: "A less precise block for decla",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := newTestService()
			documentURI := openDocument(t, service, tt.filePath)

			hover, err := service.HandleTextDocumentHover(context.Background(), &protocol.HoverParams{
				TextDocumentPositionParams: protocol.TextDocumentPositionParams{
					TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
					Position:     tt.pos,
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			if hover == nil {
				t.Fatal("expected hover information, got nil")
			}

			if !strings.Contains(hover.Contents.Value, tt.expectedPrefix) {
				t.Errorf("wrong hover information %q, want text containing %q", hover.Contents.Value, tt.expectedPrefix)
			}
		})
	}
}

func TestBlockCompletion(t *testing.T) {
	service := newTestService()
	documentURI := openDocument(t, service, LOKI_NOMAD_FILE_PATH)

	completions, err := service.HandleTextDocumentCompletion(context.Background(), &protocol.CompletionParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
			Position:     protocol.Position{Line: 14, Character: 0},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if completions == nil || len(completions.Items) == 0 {
		t.Fatal("expected completion items, got none")
	}
}

func TestMetaBlockAllowsAnyAttribute(t *testing.T) {
	assertNoErrorDiagnostics(t, GENERIC_NOMAD_FILE_PATH)
}

func TestDockerLoggingConfigBlock(t *testing.T) {
	assertNoErrorDiagnostics(t, DOCKER_LOGGING_NOMAD_FILE_PATH)
}

func TestInvalidAttributeGeneratesDiagnostic(t *testing.T) {
	diags := openDocumentDiagnostics(t, INVALID_ATTRIBUTE_NOMAD_FILE_PATH)

	var found bool
	for _, diag := range diags {
		if diag.Severity != protocol.DiagnosticSeverityError {
			continue
		}
		if strings.Contains(diag.Message, "Unexpected attribute") ||
			strings.Contains(diag.Message, "Unsupported attribute") {
			found = true
			t.Logf("correctly detected invalid attribute: %s", diag.Message)
			break
		}
	}

	if !found {
		t.Errorf("expected an unsupported attribute error, got: %v", diags)
	}
}

func assertNoErrorDiagnostics(t *testing.T, path string) {
	t.Helper()

	for _, diag := range openDocumentDiagnostics(t, path) {
		if diag.Severity == protocol.DiagnosticSeverityError {
			t.Errorf("unexpected diagnostic: %s", diag.Message)
		}
	}
}

func openDocumentDiagnostics(t *testing.T, path string) []protocol.Diagnostic {
	t.Helper()
	return openDocumentWithDiagnostics(t, newTestService(), path)
}

func openDocument(t *testing.T, service *Service, path string) protocol.DocumentURI {
	t.Helper()
	documentURI, _ := openDocumentWithDiagnosticsAndURI(t, service, path)
	return documentURI
}

func openDocumentWithDiagnostics(t *testing.T, service *Service, path string) []protocol.Diagnostic {
	t.Helper()
	_, diags := openDocumentWithDiagnosticsAndURI(t, service, path)
	return diags
}

func openDocumentWithDiagnosticsAndURI(t *testing.T, service *Service, path string) (protocol.DocumentURI, []protocol.Diagnostic) {
	t.Helper()

	absPath, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	documentURI := protocol.DocumentURI(uri.File(absPath))
	diags, err := service.HandleTextDocumentDidOpen(context.Background(), &protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{
			URI:        documentURI,
			LanguageID: "nomad-job",
			Version:    1,
			Text:       string(src),
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	if diags == nil {
		return documentURI, nil
	}

	return documentURI, *diags
}

func newTestService() *Service {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(nil, *logger)
}

func TestDidOpenReportsUndeclaredVariable(t *testing.T) {
	service := newTestService()
	uri := protocol.DocumentURI(uri.File(filepath.Join(t.TempDir(), "undeclared.nomad")))

	diags, err := service.HandleTextDocumentDidOpen(context.Background(), &protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{
			URI:        uri,
			LanguageID: "nomad-job",
			Version:    1,
			Text:       "job \"example\" {\n  datacenters = [var.dc]\n}\n",
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	requireDiagnosticContaining(t, *diags, "No declaration found")
}

func TestDidOpenAndDidChangeProduceSameDiagnostics(t *testing.T) {
	service := newTestService()
	uri := protocol.DocumentURI(uri.File(filepath.Join(t.TempDir(), "same.nomad")))
	src := "job \"example\" {\n  datacenters = [var.dc]\n  unknown    = true\n}\n"

	openDiags, err := service.HandleTextDocumentDidOpen(context.Background(), &protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{
			URI:        uri,
			LanguageID: "nomad-job",
			Version:    1,
			Text:       src,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	changeDiags, err := service.HandleTextDocumentDidChange(context.Background(), &protocol.DidChangeTextDocumentParams{
		TextDocument: protocol.VersionedTextDocumentIdentifier{
			TextDocumentIdentifier: protocol.TextDocumentIdentifier{URI: uri},
			Version:                2,
		},
		ContentChanges: []protocol.TextDocumentContentChangeEvent{{Text: src}},
	})
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(*openDiags, *changeDiags) {
		t.Fatalf("open and change diagnostics differ:\nopen: %v\nchange: %v", *openDiags, *changeDiags)
	}
	if len(*openDiags) == 0 {
		t.Fatal("expected diagnostics for the test document")
	}
}

func TestDidClosePublishesEmptyDiagnostics(t *testing.T) {
	recorder := &notificationRecorder{}
	service := New(recorder, discardLogger())

	uri, _ := openDocumentWithDiagnosticsAndURI(t, service, INVALID_ATTRIBUTE_NOMAD_FILE_PATH)

	req, err := jsonrpc2.NewNotification(protocol.MethodTextDocumentDidClose, protocol.DidCloseTextDocumentParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: uri},
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := service.Handle(context.Background(), nil, req); err != nil {
		t.Fatal(err)
	}

	notifications := recorder.diagnosticsNotifications()
	if len(notifications) != 1 {
		t.Fatalf("got %d diagnostic notifications, want 1", len(notifications))
	}
	if len(notifications[0].Diagnostics) != 0 {
		t.Fatalf("expected an empty diagnostic list, got %v", notifications[0].Diagnostics)
	}

	if _, err := service.store.GetFile(uri.Filename()); err == nil {
		t.Fatal("closed document is still in the store")
	}
}

func TestDidChangeIsDebounced(t *testing.T) {
	recorder := &notificationRecorder{}
	service := New(recorder, discardLogger())
	service.debounce = 150 * time.Millisecond

	uri := protocol.DocumentURI(uri.File(filepath.Join(t.TempDir(), "debounce.nomad")))
	src := "job \"example\" {\n  datacenters = [\"dc1\"]\n}\n"

	openReq, err := jsonrpc2.NewNotification(protocol.MethodTextDocumentDidOpen, protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{
			URI:        uri,
			LanguageID: "nomad-job",
			Version:    1,
			Text:       src,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Handle(context.Background(), nil, openReq); err != nil {
		t.Fatal(err)
	}

	// Three edits in quick succession must collapse into one validation.
	for version := int32(2); version <= 4; version++ {
		req, err := jsonrpc2.NewNotification(protocol.MethodTextDocumentDidChange, protocol.DidChangeTextDocumentParams{
			TextDocument: protocol.VersionedTextDocumentIdentifier{
				TextDocumentIdentifier: protocol.TextDocumentIdentifier{URI: uri},
				Version:                version,
			},
			ContentChanges: []protocol.TextDocumentContentChangeEvent{{Text: src}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := service.Handle(context.Background(), nil, req); err != nil {
			t.Fatal(err)
		}
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && len(recorder.diagnosticsNotifications()) < 2 {
		time.Sleep(10 * time.Millisecond)
	}

	// Give a stale timer a chance to fire before counting.
	time.Sleep(2 * service.debounce)

	notifications := recorder.diagnosticsNotifications()
	if len(notifications) != 2 {
		t.Fatalf("got %d diagnostic notifications, want open + one debounced change, got %+v", len(notifications), notifications)
	}
	if notifications[1].Version != 4 {
		t.Fatalf("debounced diagnostics published for version %d, want 4", notifications[1].Version)
	}
}

func requireDiagnosticContaining(t *testing.T, diags []protocol.Diagnostic, substring string) {
	t.Helper()

	for _, diag := range diags {
		if strings.Contains(diag.Message, substring) {
			return
		}
	}

	t.Fatalf("no diagnostic contains %q: %v", substring, diags)
}

type recordedNotification struct {
	method string
	params interface{}
}

type notificationRecorder struct {
	mu            sync.Mutex
	notifications []recordedNotification
}

func (r *notificationRecorder) Notify(ctx context.Context, method string, params interface{}) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.notifications = append(r.notifications, recordedNotification{method: method, params: params})

	return nil
}

func (r *notificationRecorder) Call(ctx context.Context, method string, params, result interface{}) (jsonrpc2.ID, error) {
	var id jsonrpc2.ID
	return id, nil
}

func (r *notificationRecorder) Go(ctx context.Context, handler jsonrpc2.Handler) {}

func (r *notificationRecorder) Close() error { return nil }

func (r *notificationRecorder) Done() <-chan struct{} { return nil }

func (r *notificationRecorder) Err() error { return nil }

func (r *notificationRecorder) diagnosticsNotifications() []protocol.PublishDiagnosticsParams {
	r.mu.Lock()
	defer r.mu.Unlock()

	var diagnostics []protocol.PublishDiagnosticsParams
	for _, notification := range r.notifications {
		if notification.method != protocol.MethodTextDocumentPublishDiagnostics {
			continue
		}
		params, ok := notification.params.(protocol.PublishDiagnosticsParams)
		if !ok {
			continue
		}
		diagnostics = append(diagnostics, params)
	}

	return diagnostics
}

func discardLogger() slog.Logger {
	return *slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestVariablesBlockDeclarationIsClean(t *testing.T) {
	src := `
variables {
  dc = "dc1"
}

locals {
  dcs = [var.dc]
}

job "example" {
  datacenters = local.dcs
}
`
	requireNoErrorDiagnostics(t, openSourceDiagnostics(t, src))
}

func TestVariableBlockDefaultIsClean(t *testing.T) {
	src := `
variable "dc" {
  default = "dc1"
}

job "example" {
  datacenters = [var.dc]
}
`
	requireNoErrorDiagnostics(t, openSourceDiagnostics(t, src))
}

func TestUndeclaredVariableReportsOneDiagnostic(t *testing.T) {
	src := `
job "example" {
  datacenters = [var.dc]
}
`
	diags := openSourceDiagnostics(t, src)

	var matches []protocol.Diagnostic
	for _, diag := range diags {
		if strings.Contains(diag.Message, `No declaration found for "var.dc"`) {
			matches = append(matches, diag)
		}
	}

	if len(matches) != 1 {
		t.Fatalf("want one undeclared-variable diagnostic, got %d in %v", len(matches), diags)
	}
	if !strings.Contains(matches[0].Message, "-var-file") {
		t.Fatalf("diagnostic does not mention -var-file: %q", matches[0].Message)
	}
}

func TestBuiltinReferenceCompletion(t *testing.T) {
	declarations := `
variables {
  dc = "dc1"
}

locals {
  dcs = [var.dc]
}

job "example" {
  meta {
    owner = "platform"
  }

  region = __CURSOR__
}
`

	tests := []struct {
		name   string
		marker string
		want   []string
	}{
		{name: "variable", marker: "var.", want: []string{"var.dc"}},
		{name: "local", marker: "local.", want: []string{"local.dcs"}},
		{name: "node", marker: "node.", want: []string{"node.unique.id", "node.datacenter"}},
		{name: "node attribute", marker: "attr.", want: []string{"attr.kernel.name", "attr.driver.docker"}},
		{name: "node meta", marker: "meta.", want: []string{"meta.owner"}},
		{name: "environment", marker: "NOMAD_", want: []string{"NOMAD_ALLOC_DIR", "NOMAD_TASK_DIR"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := strings.Replace(declarations, "__CURSOR__", tt.marker+"__CURSOR__", 1)
			labels := completionLabelsAtCursor(t, src)

			for _, want := range tt.want {
				if !contains(labels, want) {
					t.Errorf("candidate %q not offered, got %v", want, labels)
				}
			}
		})
	}
}

func TestReferenceCompletionInsideNestedBody(t *testing.T) {
	src := `
variables {
  dc = "dc1"
}

job "example" {
  group "cache" {
    task "redis" {
      driver = "docker"

      config {
        image = var.__CURSOR__
      }
    }
  }
}
`
	labels := completionLabelsAtCursor(t, src)
	if !contains(labels, "var.dc") {
		t.Fatalf("candidate %q not offered, got %v", "var.dc", labels)
	}
}

func completionLabelsAtCursor(t *testing.T, src string) []string {
	t.Helper()

	offset := strings.Index(src, "__CURSOR__")
	if offset < 0 {
		t.Fatal("source has no __CURSOR__ marker")
	}
	clean := strings.Replace(src, "__CURSOR__", "", 1)
	line, character := positionForOffset(clean, offset)

	service := newTestService()
	documentURI := protocol.DocumentURI(uri.File(filepath.Join(t.TempDir(), "completion.nomad")))
	if _, err := service.HandleTextDocumentDidOpen(context.Background(), &protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{
			URI:        documentURI,
			LanguageID: "nomad-job",
			Version:    1,
			Text:       clean,
		},
	}); err != nil {
		t.Fatal(err)
	}

	list, err := service.HandleTextDocumentCompletion(context.Background(), &protocol.CompletionParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
			Position:     protocol.Position{Line: line, Character: character},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	labels := make([]string, 0, len(list.Items))
	for _, item := range list.Items {
		labels = append(labels, item.Label)
	}

	return labels
}

func positionForOffset(src string, offset int) (uint32, uint32) {
	var line, character uint32
	for i := 0; i < offset; i++ {
		if src[i] == '\n' {
			line++
			character = 0
			continue
		}
		character++
	}

	return line, character
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}

	return false
}

func requireNoErrorDiagnostics(t *testing.T, diags []protocol.Diagnostic) {
	t.Helper()

	for _, diag := range diags {
		if diag.Severity == protocol.DiagnosticSeverityError {
			t.Errorf("unexpected diagnostic: %s", diag.Message)
		}
	}
}

func openSourceDiagnostics(t *testing.T, src string) []protocol.Diagnostic {
	t.Helper()

	service := newTestService()
	documentURI := protocol.DocumentURI(uri.File(filepath.Join(t.TempDir(), "source.nomad")))

	diags, err := service.HandleTextDocumentDidOpen(context.Background(), &protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{
			URI:        documentURI,
			LanguageID: "nomad-job",
			Version:    1,
			Text:       src,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if diags == nil {
		return nil
	}

	return *diags
}

func TestDeprecatedFieldProducesTaggedWarning(t *testing.T) {
	src := `
job "example" {
  periodic {
    cron = "@daily"
  }
}
`
	diags := openSourceDiagnostics(t, src)

	for _, diag := range diags {
		if !strings.Contains(diag.Message, `"cron" is deprecated`) {
			continue
		}
		if diag.Severity != protocol.DiagnosticSeverityWarning {
			t.Fatalf("severity = %v, want warning", diag.Severity)
		}
		if len(diag.Tags) != 1 || diag.Tags[0] != protocol.DiagnosticTagDeprecated {
			t.Fatalf("tags = %v, want the deprecated tag", diag.Tags)
		}
		return
	}

	t.Fatalf("no deprecation warning in %v", diags)
}

func TestUnknownDriverProducesWarning(t *testing.T) {
	src := `
job "example" {
  group "example" {
    task "example" {
      driver = "podman"

      config {
        image = "docker.io/library/redis:7"
      }
    }
  }
}
`
	diags := openSourceDiagnostics(t, src)

	for _, diag := range diags {
		if strings.Contains(diag.Message, `Unknown task driver "podman"`) {
			if diag.Severity != protocol.DiagnosticSeverityWarning {
				t.Fatalf("severity = %v, want warning", diag.Severity)
			}
			return
		}
	}

	t.Fatalf("no unknown-driver warning in %v", diags)
}
