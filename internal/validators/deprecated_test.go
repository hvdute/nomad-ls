package custom_validators_test

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl-lang/schema"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	schemautils "github.com/loczek/nomad-ls/internal/schemaUtils"
	custom_validators "github.com/loczek/nomad-ls/internal/validators"
)

func parseBody(t *testing.T, src string) *hclsyntax.Body {
	t.Helper()

	file, diags := hclsyntax.ParseConfig([]byte(src), "test.hcl", hcl.InitialPos)
	if diags.HasErrors() {
		t.Fatalf("parse failed: %s", diags.Error())
	}

	return file.Body.(*hclsyntax.Body)
}

func TestDeprecatedValidator_Attribute(t *testing.T) {
	body := parseBody(t, "old = true\n")
	attr := body.Attributes["old"]

	attrSchema := &schema.AttributeSchema{
		IsDeprecated: true,
		Description:  lang.Markdown("Use `new` instead."),
	}

	_, diags := custom_validators.Deprecated{}.Visit(context.Background(), attr, attrSchema)
	if len(diags) != 1 {
		t.Fatalf("got %d diagnostics, want 1", len(diags))
	}

	diag := diags[0]
	if diag.Severity != hcl.DiagWarning {
		t.Errorf("severity = %v, want warning", diag.Severity)
	}
	if diag.Summary != `"old" is deprecated` {
		t.Errorf("summary = %q", diag.Summary)
	}
	if diag.Detail != "Use `new` instead." {
		t.Errorf("detail = %q", diag.Detail)
	}
	if _, ok := diag.Extra.(schemautils.DeprecatedDiagnostic); !ok {
		t.Errorf("diagnostic is not marked as deprecated: %#v", diag.Extra)
	}
	if diag.Subject == nil {
		t.Error("expected a subject range")
	}
}

func TestDeprecatedValidator_Block(t *testing.T) {
	body := parseBody(t, "old {\n}\n")
	block := body.Blocks[0]

	blockSchema := &schema.BlockSchema{
		IsDeprecated: true,
		Description:  lang.Markdown("Use the `new` block instead."),
	}

	_, diags := custom_validators.Deprecated{}.Visit(context.Background(), block, blockSchema)
	if len(diags) != 1 {
		t.Fatalf("got %d diagnostics, want 1", len(diags))
	}

	if diags[0].Summary != `"old" is deprecated` {
		t.Errorf("summary = %q", diags[0].Summary)
	}
	if _, ok := diags[0].Extra.(schemautils.DeprecatedDiagnostic); !ok {
		t.Errorf("diagnostic is not marked as deprecated: %#v", diags[0].Extra)
	}
}

func TestDeprecatedValidator_IgnoresCurrentConfiguration(t *testing.T) {
	body := parseBody(t, "current = true\n")

	_, diags := custom_validators.Deprecated{}.Visit(context.Background(), body.Attributes["current"], &schema.AttributeSchema{})
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %s", diags.Error())
	}
}

func TestDeprecatedFieldsAreWarnings(t *testing.T) {
	src := `
job "example" {
  periodic {
    cron = "@daily"
  }

  group "example" {
    max_client_disconnect = "1h"

    task "example" {
      driver = "exec"

      resources {
        disk = 256
        iops = 10
      }
    }
  }
}`

	diags := validateJobSource(t, src)

	var warnings hcl.Diagnostics
	for _, diag := range diags {
		if diag.Severity == hcl.DiagWarning {
			warnings = append(warnings, diag)
		}
		if diag.Severity == hcl.DiagError && strings.Contains(diag.Summary, "deprecated") {
			t.Errorf("deprecated field reported as an error: %s", diag.Summary)
		}
	}

	if len(warnings) != 4 {
		t.Fatalf("got %d deprecation warnings, want 4: %s", len(warnings), diags.Error())
	}

	for _, diag := range warnings {
		if _, ok := diag.Extra.(schemautils.DeprecatedDiagnostic); !ok {
			t.Errorf("%q is not marked as deprecated", diag.Summary)
		}
	}
}
