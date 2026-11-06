package job_test

import (
	"testing"

	"github.com/hashicorp/hcl/v2"
)

func TestLogsEnabledIsDeprecated(t *testing.T) {
	src := `
job "example" {
  group "example" {
    task "example" {
      driver = "docker"

      config {
        image = "redis:7"
      }

      logs {
        enabled = true
      }
    }
  }
}
`

	diags := validateJobSource(t, src)

	if errors := withSeverity(diags, hcl.DiagError); len(errors) != 0 {
		t.Fatalf("deprecated enabled must not produce errors: %s", errors.Error())
	}

	requireDiagnostic(t, diags, hcl.DiagWarning, `"enabled" is deprecated`, "disabled")
}

func TestLogsDisabled(t *testing.T) {
	src := `
job "example" {
  group "example" {
    task "example" {
      driver = "docker"

      config {
        image = "redis:7"
      }

      logs {
        max_files     = 3
        max_file_size = 5
        disabled      = false
      }
    }
  }
}
`

	requireNoDiagnostics(t, validateJobSource(t, src))
}
