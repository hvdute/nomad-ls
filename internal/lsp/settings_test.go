package lsp

import (
	"bytes"
	"context"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.lsp.dev/jsonrpc2"
	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"

	"github.com/loczek/nomad-ls/internal/config"
)

func initializeWithOptions(t *testing.T, service *Service, capabilities map[string]any, options any) {
	t.Helper()

	params := map[string]any{
		"processId":    nil,
		"capabilities": capabilities,
	}
	if options != nil {
		params["initializationOptions"] = options
	}

	req, err := jsonrpc2.NewCall(jsonrpc2.NewStringID("1"), protocol.MethodInitialize, params)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Handle(context.Background(), nil, req); err != nil {
		t.Fatal(err)
	}
}

func sendDidChangeConfiguration(t *testing.T, service *Service, settings any) {
	t.Helper()

	req, err := jsonrpc2.NewNotification(protocol.MethodWorkspaceDidChangeConfiguration, protocol.DidChangeConfigurationParams{
		Settings: settings,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Handle(context.Background(), nil, req); err != nil {
		t.Fatalf("handle didChangeConfiguration: %v", err)
	}
}

func waitFor(t *testing.T, deadline time.Duration, condition func() bool, failure string) {
	t.Helper()

	until := time.Now().Add(deadline)
	for time.Now().Before(until) {
		if condition() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}

	t.Fatal(failure)
}

func TestInvalidSettingFallsBackWithWarning(t *testing.T) {
	logs := &bytes.Buffer{}
	service := New(nil, *slog.New(slog.NewTextHandler(logs, nil)))

	initializeWithOptions(t, service, map[string]any{}, map[string]any{
		"nomad-ls": map[string]any{
			"diagnostics": map[string]any{"mode": "sideways"},
		},
	})

	if !strings.Contains(logs.String(), "diagnostics.mode") {
		t.Errorf("no warning about the invalid diagnostics mode: %s", logs.String())
	}
	if got := service.currentSettings().Diagnostics.Mode; got != config.ModeAuto {
		t.Errorf("diagnostics mode = %q, want the default %q", got, config.ModeAuto)
	}
}

func TestInitializationOptionsAreApplied(t *testing.T) {
	service := New(nil, discardLogger())

	initializeWithOptions(t, service, map[string]any{}, map[string]any{
		"nomad-ls": map[string]any{
			"diagnostics": map[string]any{"mode": "push", "debounce": "10ms"},
			"validation":  map[string]any{"deprecated": false},
			"drivers":     map[string]any{"configStrictness": "loose"},
			"formatting":  map[string]any{"enabled": false},
		},
	})

	settings := service.currentSettings()
	if settings.Diagnostics.Mode != config.ModePush {
		t.Errorf("diagnostics mode = %q, want push", settings.Diagnostics.Mode)
	}
	if settings.Diagnostics.Debounce != 10*time.Millisecond {
		t.Errorf("debounce = %v, want 10ms", settings.Diagnostics.Debounce)
	}
	if settings.Validation.Deprecated {
		t.Error("deprecated validation was not disabled")
	}
	if settings.Drivers.ConfigStrictness != config.StrictnessLoose {
		t.Errorf("driver strictness = %q, want loose", settings.Drivers.ConfigStrictness)
	}
	if settings.Formatting.Enabled {
		t.Error("formatting was not disabled")
	}
}

func TestDidChangeConfigurationDisablesReferenceValidation(t *testing.T) {
	recorder := &notificationRecorder{}
	service := New(recorder, discardLogger())

	documentURI := sendDidOpen(t, service, "job \"example\" {\n  datacenters = [var.zone]\n}\n")
	notifications := recorder.diagnosticsNotifications()
	if len(notifications) == 0 || !hasDiagnosticContaining(notifications[len(notifications)-1].Diagnostics, "No declaration found") {
		t.Fatalf("expected an undeclared variable diagnostic, got %v", notifications)
	}

	sendDidChangeConfiguration(t, service, map[string]any{
		"nomad-ls": map[string]any{"validation": map[string]any{"references": false}},
	})

	waitFor(t, 3*time.Second, func() bool {
		notifications := recorder.diagnosticsNotifications()
		for i := len(notifications) - 1; i >= 0; i-- {
			if notifications[i].URI != documentURI {
				continue
			}
			if !hasDiagnosticContaining(notifications[i].Diagnostics, "No declaration found") {
				return true
			}
		}
		return false
	}, "reference validation did not take effect without a restart")
}

func TestDidChangeConfigurationDisablesFormatting(t *testing.T) {
	service := New(nil, discardLogger())
	documentURI := protocol.DocumentURI(uri.File(filepath.Join(t.TempDir(), "format.nomad")))

	if _, err := service.HandleTextDocumentDidOpen(context.Background(), &protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{
			URI:        documentURI,
			LanguageID: "nomad-job",
			Version:    1,
			Text:       "job \"example\" {\ndatacenters=[\"dc1\"]\n}\n",
		},
	}); err != nil {
		t.Fatal(err)
	}

	edits, err := service.HandleTextDocumentFormatting(context.Background(), &protocol.DocumentFormattingParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
		Options:      protocol.FormattingOptions{InsertSpaces: true, TabSize: 2},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(edits) == 0 {
		t.Fatal("formatting is disabled before the setting changes")
	}

	sendDidChangeConfiguration(t, service, map[string]any{
		"formatting": map[string]any{"enabled": false},
	})

	waitFor(t, 3*time.Second, func() bool {
		return !service.currentSettings().Formatting.Enabled
	}, "formatting setting did not take effect")

	edits, err = service.HandleTextDocumentFormatting(context.Background(), &protocol.DocumentFormattingParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: documentURI},
		Options:      protocol.FormattingOptions{InsertSpaces: true, TabSize: 2},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(edits) != 0 {
		t.Errorf("formatting returned %d edits after being disabled", len(edits))
	}
}

const driverConfigSource = `job "example" {
  group "g" {
    task "t" {
      driver = "docker"

      config {
        image = "redis:7"
        bogus = true
      }
    }
  }
}
`

func TestDidChangeConfigurationLoosensDriverConfig(t *testing.T) {
	recorder := &notificationRecorder{}
	service := New(recorder, discardLogger())

	documentURI := sendDidOpen(t, service, driverConfigSource)
	notifications := recorder.diagnosticsNotifications()
	if len(notifications) == 0 || !hasDiagnosticContaining(notifications[len(notifications)-1].Diagnostics, "bogus") {
		t.Fatalf("expected a diagnostic for the unknown config key, got %v", notifications)
	}

	sendDidChangeConfiguration(t, service, map[string]any{
		"nomad-ls": map[string]any{"drivers": map[string]any{"configStrictness": "loose"}},
	})

	waitFor(t, 3*time.Second, func() bool {
		notifications := recorder.diagnosticsNotifications()
		for i := len(notifications) - 1; i >= 0; i-- {
			if notifications[i].URI != documentURI {
				continue
			}
			if !hasDiagnosticContaining(notifications[i].Diagnostics, "bogus") {
				return true
			}
		}
		return false
	}, "loose driver config strictness did not take effect")
}

func TestConfigParseMergesIntoDefaults(t *testing.T) {
	settings, warnings := config.Parse([]byte(`{"validation": {"references": false}}`))
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	if settings.Validation.References {
		t.Error("references validation was not disabled")
	}
	if !settings.Validation.Schema {
		t.Error("an unspecified setting did not keep its default")
	}
}
