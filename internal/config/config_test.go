package config

import (
	"strings"
	"testing"
	"time"
)

func TestDefault(t *testing.T) {
	cfg := Default()

	if cfg.Diagnostics.Mode != ModeAuto {
		t.Errorf("diagnostics mode = %q, want %q", cfg.Diagnostics.Mode, ModeAuto)
	}
	if cfg.Diagnostics.Debounce != DefaultDebounce {
		t.Errorf("debounce = %v, want %v", cfg.Diagnostics.Debounce, DefaultDebounce)
	}
	if !cfg.Validation.Schema || !cfg.Validation.References || !cfg.Validation.AttributeTypes ||
		!cfg.Validation.AllowedValues || !cfg.Validation.JobRules || !cfg.Validation.Deprecated {
		t.Errorf("validation defaults are not all enabled: %+v", cfg.Validation)
	}
	if cfg.Drivers.ConfigStrictness != StrictnessStrict {
		t.Errorf("driver strictness = %q, want %q", cfg.Drivers.ConfigStrictness, StrictnessStrict)
	}
	if !cfg.Formatting.Enabled {
		t.Error("formatting is disabled by default")
	}
	if cfg.InlayHints.Enabled != nil {
		t.Error("inlay hints should follow the client capability by default")
	}
	if len(cfg.VariableFiles) != 1 || cfg.VariableFiles[0] != "**/*.vars.hcl" {
		t.Errorf("variable file patterns = %v", cfg.VariableFiles)
	}
}

func TestParseEmptyKeepsDefaults(t *testing.T) {
	for _, raw := range []string{"", "  ", "null", "{}", `{"unknown": true}`} {
		cfg, warnings := Parse([]byte(raw))
		if len(warnings) != 0 {
			t.Errorf("Parse(%q) warned: %v", raw, warnings)
		}
		if cfg.Diagnostics.Mode != ModeAuto || !cfg.Validation.References {
			t.Errorf("Parse(%q) did not keep the defaults: %+v", raw, cfg)
		}
	}
}

func TestParseFullConfig(t *testing.T) {
	cfg, warnings := Parse([]byte(`{
		"diagnostics": {"mode": "push", "debounce": "50ms"},
		"validation": {
			"schema": false,
			"references": false,
			"attributeTypes": false,
			"allowedValues": false,
			"jobRules": false,
			"deprecated": false
		},
		"drivers": {"configStrictness": "loose"},
		"formatting": {"enabled": false},
		"inlayHints": {"enabled": true},
		"variableFiles": ["**/*.vars.hcl", "*.tfvars"]
	}`))
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}

	if cfg.Diagnostics.Mode != ModePush {
		t.Errorf("mode = %q, want push", cfg.Diagnostics.Mode)
	}
	if cfg.Diagnostics.Debounce != 50*time.Millisecond {
		t.Errorf("debounce = %v, want 50ms", cfg.Diagnostics.Debounce)
	}
	if cfg.Validation.Schema || cfg.Validation.References || cfg.Validation.AttributeTypes ||
		cfg.Validation.AllowedValues || cfg.Validation.JobRules || cfg.Validation.Deprecated {
		t.Errorf("validation toggles were not applied: %+v", cfg.Validation)
	}
	if cfg.Drivers.ConfigStrictness != StrictnessLoose {
		t.Errorf("strictness = %q, want loose", cfg.Drivers.ConfigStrictness)
	}
	if cfg.Formatting.Enabled {
		t.Error("formatting was not disabled")
	}
	if cfg.InlayHints.Enabled == nil || !*cfg.InlayHints.Enabled {
		t.Error("inlay hints were not enabled")
	}
	if len(cfg.VariableFiles) != 2 {
		t.Errorf("variable files = %v, want two patterns", cfg.VariableFiles)
	}
}

func TestParseNestedSettings(t *testing.T) {
	cfg, warnings := Parse([]byte(`{"nomad-ls": {"diagnostics": {"mode": "pull"}}}`))
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	if cfg.Diagnostics.Mode != ModePull {
		t.Errorf("mode = %q, want pull", cfg.Diagnostics.Mode)
	}
}

func TestParseDebounceAsMilliseconds(t *testing.T) {
	cfg, warnings := Parse([]byte(`{"diagnostics": {"debounce": 750}}`))
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	if cfg.Diagnostics.Debounce != 750*time.Millisecond {
		t.Errorf("debounce = %v, want 750ms", cfg.Diagnostics.Debounce)
	}
}

func TestParseInvalidValuesKeepDefaults(t *testing.T) {
	tests := []struct {
		name        string
		raw         string
		warningPart string
	}{
		{"mode", `{"diagnostics": {"mode": "sideways"}}`, "diagnostics.mode"},
		{"debounce text", `{"diagnostics": {"debounce": "soon"}}`, "diagnostics.debounce"},
		{"debounce range", `{"diagnostics": {"debounce": "10m"}}`, "diagnostics.debounce"},
		{"strictness", `{"drivers": {"configStrictness": "careful"}}`, "drivers.configStrictness"},
		{"malformed", `{`, "invalid settings"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, warnings := Parse([]byte(tt.raw))
			if len(warnings) == 0 {
				t.Fatalf("Parse(%q) produced no warning", tt.raw)
			}
			if !strings.Contains(warnings[0], tt.warningPart) {
				t.Errorf("warning %q does not mention %q", warnings[0], tt.warningPart)
			}

			defaults := Default()
			if cfg.Diagnostics.Mode != defaults.Diagnostics.Mode {
				t.Errorf("mode = %q, want the default %q", cfg.Diagnostics.Mode, defaults.Diagnostics.Mode)
			}
			if cfg.Diagnostics.Debounce != defaults.Diagnostics.Debounce {
				t.Errorf("debounce = %v, want the default %v", cfg.Diagnostics.Debounce, defaults.Diagnostics.Debounce)
			}
			if cfg.Drivers.ConfigStrictness != defaults.Drivers.ConfigStrictness {
				t.Errorf("strictness = %q, want the default %q", cfg.Drivers.ConfigStrictness, defaults.Drivers.ConfigStrictness)
			}
		})
	}
}

func TestParseVariableFiles(t *testing.T) {
	cfg, warnings := Parse([]byte(`{"variableFiles": ["**/*.vars", "bad[pattern"]}`))
	if len(warnings) != 1 || !strings.Contains(warnings[0], "bad[pattern") {
		t.Fatalf("warnings = %v, want one warning about the invalid pattern", warnings)
	}
	if len(cfg.VariableFiles) != 1 || cfg.VariableFiles[0] != "**/*.vars" {
		t.Errorf("variable files = %v, want only the valid pattern", cfg.VariableFiles)
	}

	cfg, warnings = Parse([]byte(`{"variableFiles": ["["]}`))
	if len(warnings) != 1 {
		t.Fatalf("warnings = %v, want one warning", warnings)
	}
	if len(cfg.VariableFiles) != 1 || cfg.VariableFiles[0] != "**/*.vars.hcl" {
		t.Errorf("variable files = %v, want the default after an entirely invalid list", cfg.VariableFiles)
	}
}

func TestParseDoesNotMutateDefaults(t *testing.T) {
	cfg, _ := Parse([]byte(`{"variableFiles": ["*.vars"]}`))
	cfg.VariableFiles[0] = "mutated"

	if Default().VariableFiles[0] != "**/*.vars.hcl" {
		t.Error("Default() returned a shared variable file slice")
	}
}
