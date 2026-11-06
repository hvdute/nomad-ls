package job_test

import (
	"testing"

	"github.com/hashicorp/hcl/v2"
)

func TestGroupMaxRunDuration(t *testing.T) {
	src := `
job "example" {
  type = "batch"

  group "example" {
    max_run_duration = "1h"

    task "example" {
      driver = "docker"

      config {
        image = "redis:7"
      }
    }
  }
}
`

	requireNoDiagnostics(t, validateJobSource(t, src))
}

func TestGroupDeprecatedDisconnectAttributes(t *testing.T) {
	testCases := []struct {
		name    string
		attr    string
		value   string
		summary string
		detail  string
	}{
		{
			name:    "max_client_disconnect",
			attr:    "max_client_disconnect",
			value:   `"5m"`,
			summary: `"max_client_disconnect" is deprecated`,
			detail:  "disconnect.lost_after",
		},
		{
			name:    "stop_after_client_disconnect",
			attr:    "stop_after_client_disconnect",
			value:   `"5m"`,
			summary: `"stop_after_client_disconnect" is deprecated`,
			detail:  "disconnect.stop_on_client_after",
		},
		{
			name:    "prevent_reschedule_on_lost",
			attr:    "prevent_reschedule_on_lost",
			value:   "true",
			summary: `"prevent_reschedule_on_lost" is deprecated`,
			detail:  "disconnect.replace",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			src := `
job "example" {
  type = "service"

  group "example" {
    ` + tc.attr + ` = ` + tc.value + `

    task "example" {
      driver = "docker"

      config {
        image = "redis:7"
      }
    }
  }
}
`

			diags := validateJobSource(t, src)

			requireDiagnostic(t, diags, hcl.DiagWarning, tc.summary, tc.detail)

			if errors := withSeverity(diags, hcl.DiagError); len(errors) != 0 {
				t.Fatalf("deprecated attribute must not produce errors: %s", errors.Error())
			}
		})
	}
}

func TestGroupAttributeCandidates(t *testing.T) {
	candidates := completionAtCursor(t, `
job "example" {
  group "example" {
    __CURSOR__
  }
}
`)

	for _, name := range []string{
		"max_run_duration",
		"max_client_disconnect",
		"stop_after_client_disconnect",
		"prevent_reschedule_on_lost",
	} {
		requireCandidate(t, candidates, name)
	}
}
