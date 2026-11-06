package lsp

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"go.lsp.dev/protocol"

	"github.com/loczek/nomad-ls/internal/config"
	"github.com/loczek/nomad-ls/internal/store"
)

// applyConfig replaces the active settings and pushes the parts that other
// components need. It takes effect immediately: no restart is required.
func (s *Service) applyConfig(settings config.Config, warnings []string) {
	for _, warning := range warnings {
		s.logger.Warn("invalid setting", slog.String("setting", warning))
	}

	s.mu.Lock()
	s.settings = settings
	s.debounce = settings.Diagnostics.Debounce
	s.mu.Unlock()

	s.store.SetValidationSettings(store.ValidationSettings{
		Schema:         settings.Validation.Schema,
		AttributeTypes: settings.Validation.AttributeTypes,
		AllowedValues:  settings.Validation.AllowedValues,
		JobRules:       settings.Validation.JobRules,
		Deprecated:     settings.Validation.Deprecated,
	})
	s.store.SetVariableFilePatterns(settings.VariableFiles)
}

// currentSettings returns a copy of the active settings.
func (s *Service) currentSettings() config.Config {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.settings
}

// debounceDuration is the delay before a didChange validation runs.
func (s *Service) debounceDuration() time.Duration {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.debounce <= 0 {
		return config.DefaultDebounce
	}

	return s.debounce
}

// handleDidChangeConfiguration re-reads the settings. When the client
// supports workspace/configuration, the settings are pulled again, because
// the notification payload is not authoritative for every client.
func (s *Service) handleDidChangeConfiguration(ctx context.Context, params *protocol.DidChangeConfigurationParams) {
	s.mu.RLock()
	canPull := s.client.configuration
	s.mu.RUnlock()

	pulled := false
	if canPull {
		pulled = s.pullConfiguration(ctx)
	}
	if !pulled && params != nil && params.Settings != nil {
		raw, err := json.Marshal(params.Settings)
		if err == nil {
			settings, warnings := config.Parse(raw)
			s.applyConfig(settings, warnings)
		} else {
			s.logger.Warn("failed to encode the changed settings", slog.String("error", err.Error()))
		}
	}

	// New validation toggles and variable file patterns change the result,
	// so the open documents are validated again and the workspace is
	// re-indexed with the new patterns.
	s.indexWorkspace(ctx)
}

// pullConfiguration asks the client for the "nomad-ls" settings section.
// It reports whether the settings were applied.
func (s *Service) pullConfiguration(ctx context.Context) bool {
	s.mu.RLock()
	enabled := s.client.configuration
	s.mu.RUnlock()

	if !enabled || s.con == nil {
		return false
	}

	var result []json.RawMessage
	_, err := s.con.Call(ctx, protocol.MethodWorkspaceConfiguration, protocol.ConfigurationParams{
		Items: []protocol.ConfigurationItem{{Section: "nomad-ls"}},
	}, &result)
	if err != nil {
		s.logger.Debug("failed to pull settings", slog.String("error", err.Error()))
		return false
	}
	if len(result) == 0 || len(result[0]) == 0 || string(result[0]) == "null" {
		return false
	}

	settings, warnings := config.Parse(result[0])
	s.applyConfig(settings, warnings)

	return true
}

// filterDriverConfigDiagnostics drops diagnostics whose subject lies inside a
// driver config block. It implements the "loose" driver config strictness,
// where the bundled driver schemas are not enforced.
func filterDriverConfigDiagnostics(diags hcl.Diagnostics, file *hcl.File) hcl.Diagnostics {
	if file == nil {
		return diags
	}

	configRanges := driverConfigRanges(file.Body)
	if len(configRanges) == 0 {
		return diags
	}

	filtered := make(hcl.Diagnostics, 0, len(diags))
	for _, diag := range diags {
		if diag.Subject != nil && withinRanges(*diag.Subject, configRanges) {
			continue
		}
		filtered = append(filtered, diag)
	}

	return filtered
}

// driverConfigRanges returns the ranges of every config block, at any depth.
func driverConfigRanges(body hcl.Body) []hcl.Range {
	syntaxBody, ok := body.(*hclsyntax.Body)
	if !ok {
		return nil
	}

	var ranges []hcl.Range
	var walk func(*hclsyntax.Body)
	walk = func(current *hclsyntax.Body) {
		for _, block := range current.Blocks {
			if block.Type == "config" {
				ranges = append(ranges, block.Range())
			}
			if block.Body != nil {
				walk(block.Body)
			}
		}
	}
	walk(syntaxBody)

	return ranges
}

func withinRanges(candidate hcl.Range, ranges []hcl.Range) bool {
	for _, container := range ranges {
		if candidate.Filename != container.Filename {
			continue
		}
		if candidate.Start.Byte >= container.Start.Byte && candidate.End.Byte <= container.End.Byte {
			return true
		}
	}

	return false
}
