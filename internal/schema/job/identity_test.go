package job_test

import (
	"strings"
	"testing"

	"github.com/loczek/nomad-ls/internal/schema/job"
)

func TestIdentityFields(t *testing.T) {
	src := `
job "example" {
  group "example" {
    task "example" {
      driver = "docker"

      config {
        image = "redis:7"
      }

      identity {
        name         = "custom"
        aud          = ["nomadproject.io"]
        extra_claims = ["foo"]
        service_name = "example-service"
        change_mode  = "signal"
        change_signal = "SIGHUP"
      }
    }
  }
}
`

	requireNoDiagnostics(t, validateJobSource(t, src))
}

func TestIdentityChangeModeCompletion(t *testing.T) {
	candidates := completionAtCursor(t, `
job "example" {
  group "example" {
    task "example" {
      identity {
        change_mode = "__CURSOR__"
      }
    }
  }
}
`)

	for _, mode := range []string{"noop", "restart", "signal"} {
		requireCandidate(t, candidates, mode)
	}
}

func TestIdentityDescriptionsAreNotDuplicated(t *testing.T) {
	filepath := job.IdentitySchema.Attributes["filepath"].Description.Value
	if strings.Contains(filepath, "30s") || strings.Contains(filepath, "TTL") {
		t.Errorf("filepath description contains copied TTL text: %q", filepath)
	}

	ttl := job.IdentitySchema.Attributes["ttl"].Description.Value
	if count := strings.Count(ttl, "You may not set a TTL on the default identity."); count != 1 {
		t.Errorf("ttl description repeats the TTL caveat %d times: %q", count, ttl)
	}
}
