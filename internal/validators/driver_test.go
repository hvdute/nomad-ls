package custom_validators_test

import (
	"strings"
	"testing"

	"github.com/hashicorp/hcl/v2"
)

func TestUnknownDriverIsWarning(t *testing.T) {
	src := `
job "example" {
  group "example" {
    task "example" {
      driver = "podman"

      config {
        image    = "docker.io/library/redis:7"
        anything = "goes"
      }
    }
  }
}`

	diags := validateJobSource(t, src)

	var matches hcl.Diagnostics
	for _, diag := range diags {
		if strings.Contains(diag.Summary, `Unknown task driver "podman"`) {
			matches = append(matches, diag)
		}
		if diag.Severity == hcl.DiagError {
			t.Errorf("unexpected error for a third-party driver: %s\n%s", diag.Summary, diag.Detail)
		}
	}

	if len(matches) != 1 {
		t.Fatalf("got %d unknown-driver warnings, want 1: %s", len(matches), diags.Error())
	}
	if matches[0].Severity != hcl.DiagWarning {
		t.Errorf("severity = %v, want warning", matches[0].Severity)
	}
	if !strings.Contains(matches[0].Detail, "docker") {
		t.Errorf("detail does not list built-in drivers: %q", matches[0].Detail)
	}
	if matches[0].Subject == nil {
		t.Error("expected a subject range")
	}
}

func TestBuiltInDriverHasNoWarning(t *testing.T) {
	for _, driver := range []string{"docker", "exec", "java", "qemu", "raw_exec"} {
		t.Run(driver, func(t *testing.T) {
			src := `
job "example" {
  group "example" {
    task "example" {
      driver = "` + driver + `"
    }
  }
}`

			for _, diag := range validateJobSource(t, src) {
				if strings.Contains(diag.Summary, "Unknown task driver") {
					t.Errorf("unexpected warning for built-in driver %q: %s", driver, diag.Summary)
				}
			}
		})
	}
}

func TestUnknownDriverExpressionIsSkipped(t *testing.T) {
	src := `
job "example" {
  group "example" {
    task "example" {
      driver = var.driver
    }
  }
}`

	for _, diag := range validateJobSource(t, src) {
		if strings.Contains(diag.Summary, "Unknown task driver") {
			t.Errorf("unexpected warning for a dynamic driver: %s", diag.Summary)
		}
	}
}
