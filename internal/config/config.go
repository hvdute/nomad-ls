// Package config defines the user-facing settings of nomad-ls.
package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"strings"
	"time"
)

// Diagnostics mode values.
const (
	ModeAuto = "auto"
	ModePush = "push"
	ModePull = "pull"
)

// Driver configuration strictness values.
const (
	// StrictnessStrict validates driver config blocks against the bundled
	// driver schemas.
	StrictnessStrict = "strict"
	// StrictnessLoose does not report diagnostics inside driver config
	// blocks.
	StrictnessLoose = "loose"
)

// DefaultDebounce is how long didChange waits before validating a document.
const DefaultDebounce = 200 * time.Millisecond

// DefaultVariableFiles matches the variable files of Nomad's -var-file flag.
var DefaultVariableFiles = []string{"**/*.vars.hcl"}

// Config is the complete settings model.
type Config struct {
	Diagnostics   Diagnostics `json:"diagnostics"`
	Validation    Validation  `json:"validation"`
	Drivers       Drivers     `json:"drivers"`
	Formatting    Formatting  `json:"formatting"`
	InlayHints    InlayHints  `json:"inlayHints"`
	VariableFiles []string    `json:"variableFiles"`
}

// Diagnostics controls how and when diagnostics are produced.
type Diagnostics struct {
	// Mode is "auto" (pull when the client supports it), "push", or "pull".
	Mode string `json:"mode"`
	// Debounce delays didChange validation by this duration.
	Debounce time.Duration `json:"debounce"`
}

// Validation toggles the groups of validators.
type Validation struct {
	// Schema enables the schema validators (unexpected fields, required
	// fields, block counts, and block labels).
	Schema bool `json:"schema"`
	// References enables the undeclared var./local. reference check.
	References bool `json:"references"`
	// AttributeTypes enables the attribute type check.
	AttributeTypes bool `json:"attributeTypes"`
	// AllowedValues enables the enum check.
	AllowedValues bool `json:"allowedValues"`
	// JobRules enables the cross-field job rules.
	JobRules bool `json:"jobRules"`
	// Deprecated reports deprecated fields.
	Deprecated bool `json:"deprecated"`
}

// Drivers controls the driver configuration checks.
type Drivers struct {
	// ConfigStrictness is "strict" or "loose".
	ConfigStrictness string `json:"configStrictness"`
}

// Formatting controls the formatting features.
type Formatting struct {
	// Enabled turns document, range, and on-type formatting on or off.
	Enabled bool `json:"enabled"`
}

// InlayHints controls the inlay hints. A nil Enabled follows the client
// capability.
type InlayHints struct {
	Enabled *bool `json:"enabled,omitempty"`
}

// Default returns the settings used when the user configures nothing.
func Default() Config {
	return Config{
		Diagnostics: Diagnostics{
			Mode:     ModeAuto,
			Debounce: DefaultDebounce,
		},
		Validation: Validation{
			Schema:         true,
			References:     true,
			AttributeTypes: true,
			AllowedValues:  true,
			JobRules:       true,
			Deprecated:     true,
		},
		Drivers: Drivers{
			ConfigStrictness: StrictnessStrict,
		},
		Formatting: Formatting{
			Enabled: true,
		},
		VariableFiles: append([]string(nil), DefaultVariableFiles...),
	}
}

// Parse reads settings from JSON. The result starts from defaults, so a
// setting that is absent or invalid keeps its default value. Each invalid
// value is reported as a warning; parsing never fails.
//
// The JSON may be the settings object itself or an object with a "nomad-ls"
// key, which is how editors usually nest server settings.
func Parse(raw []byte) (Config, []string) {
	settings := Default()
	warnings := make([]string, 0)

	raw = unwrap(raw)
	if len(bytes.TrimSpace(raw)) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return settings, warnings
	}

	decoded := rawSettings{}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	// Unknown keys are ignored: editors may send shared settings.
	if err := decoder.Decode(&decoded); err != nil {
		return settings, []string{fmt.Sprintf("invalid settings: %v", err)}
	}

	if decoded.Diagnostics != nil {
		if decoded.Diagnostics.Mode != nil {
			mode := strings.ToLower(strings.TrimSpace(*decoded.Diagnostics.Mode))
			switch mode {
			case ModeAuto, ModePush, ModePull:
				settings.Diagnostics.Mode = mode
			default:
				warnings = append(warnings, fmt.Sprintf(
					"invalid value %q for diagnostics.mode; using %q",
					*decoded.Diagnostics.Mode, settings.Diagnostics.Mode))
			}
		}
		if len(decoded.Diagnostics.Debounce) > 0 {
			debounce, ok := parseDuration(decoded.Diagnostics.Debounce)
			switch {
			case !ok:
				warnings = append(warnings, fmt.Sprintf(
					"invalid value %q for diagnostics.debounce; using %q",
					string(decoded.Diagnostics.Debounce), settings.Diagnostics.Debounce))
			case debounce < 0 || debounce > time.Minute:
				warnings = append(warnings, fmt.Sprintf(
					"out-of-range value %q for diagnostics.debounce; using %q",
					debounce, settings.Diagnostics.Debounce))
			default:
				settings.Diagnostics.Debounce = debounce
			}
		}
	}

	if decoded.Validation != nil {
		applyBool(&settings.Validation.Schema, decoded.Validation.Schema)
		applyBool(&settings.Validation.References, decoded.Validation.References)
		applyBool(&settings.Validation.AttributeTypes, decoded.Validation.AttributeTypes)
		applyBool(&settings.Validation.AllowedValues, decoded.Validation.AllowedValues)
		applyBool(&settings.Validation.JobRules, decoded.Validation.JobRules)
		applyBool(&settings.Validation.Deprecated, decoded.Validation.Deprecated)
	}

	if decoded.Drivers != nil && decoded.Drivers.ConfigStrictness != nil {
		strictness := strings.ToLower(strings.TrimSpace(*decoded.Drivers.ConfigStrictness))
		switch strictness {
		case StrictnessStrict, StrictnessLoose:
			settings.Drivers.ConfigStrictness = strictness
		default:
			warnings = append(warnings, fmt.Sprintf(
				"invalid value %q for drivers.configStrictness; using %q",
				*decoded.Drivers.ConfigStrictness, settings.Drivers.ConfigStrictness))
		}
	}

	if decoded.Formatting != nil {
		applyBool(&settings.Formatting.Enabled, decoded.Formatting.Enabled)
	}

	if decoded.InlayHints != nil && decoded.InlayHints.Enabled != nil {
		enabled := *decoded.InlayHints.Enabled
		settings.InlayHints.Enabled = &enabled
	}

	if decoded.VariableFiles != nil {
		patterns, invalid := validatePatterns(*decoded.VariableFiles)
		if len(patterns) == 0 && len(invalid) > 0 {
			// An entirely invalid list must not disable variable files.
			warnings = append(warnings, fmt.Sprintf(
				"invalid variable file patterns %v; using %v", invalid, DefaultVariableFiles))
		} else {
			for _, pattern := range invalid {
				warnings = append(warnings, fmt.Sprintf(
					"invalid variable file pattern %q; the pattern is ignored", pattern))
			}
			if len(patterns) > 0 {
				settings.VariableFiles = patterns
			}
		}
	}

	return settings, warnings
}

// unwrap returns the "nomad-ls" member of the settings object when present.
func unwrap(raw []byte) json.RawMessage {
	wrapper := map[string]json.RawMessage{}
	if err := json.Unmarshal(raw, &wrapper); err != nil {
		return raw
	}

	if nested, ok := wrapper["nomad-ls"]; ok {
		return nested
	}

	return raw
}

type rawSettings struct {
	Diagnostics *struct {
		Mode     *string         `json:"mode"`
		Debounce json.RawMessage `json:"debounce"`
	} `json:"diagnostics"`
	Validation *struct {
		Schema         *bool `json:"schema"`
		References     *bool `json:"references"`
		AttributeTypes *bool `json:"attributeTypes"`
		AllowedValues  *bool `json:"allowedValues"`
		JobRules       *bool `json:"jobRules"`
		Deprecated     *bool `json:"deprecated"`
	} `json:"validation"`
	Drivers *struct {
		ConfigStrictness *string `json:"configStrictness"`
	} `json:"drivers"`
	Formatting *struct {
		Enabled *bool `json:"enabled"`
	} `json:"formatting"`
	InlayHints *struct {
		Enabled *bool `json:"enabled"`
	} `json:"inlayHints"`
	VariableFiles *[]string `json:"variableFiles"`
}

func applyBool(target *bool, value *bool) {
	if value != nil {
		*target = *value
	}
}

// parseDuration accepts an HCL-style duration string or a number of
// milliseconds.
func parseDuration(raw json.RawMessage) (time.Duration, bool) {
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		duration, err := time.ParseDuration(text)
		if err != nil {
			return 0, false
		}

		return duration, true
	}

	var milliseconds float64
	if err := json.Unmarshal(raw, &milliseconds); err != nil {
		return 0, false
	}

	return time.Duration(milliseconds * float64(time.Millisecond)), true
}

func validatePatterns(patterns []string) ([]string, []string) {
	valid := make([]string, 0, len(patterns))
	invalid := make([]string, 0)

	for _, pattern := range patterns {
		pattern = strings.TrimSpace(pattern)
		if pattern == "" {
			continue
		}
		if !validPattern(pattern) {
			invalid = append(invalid, pattern)
			continue
		}
		valid = append(valid, pattern)
	}

	return valid, invalid
}

func validPattern(pattern string) bool {
	candidate := strings.TrimPrefix(pattern, "**/")
	_, err := path.Match(candidate, "test")

	return err == nil
}
