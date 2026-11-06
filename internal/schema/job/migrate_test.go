package job_test

import (
	"testing"

	"github.com/hashicorp/hcl/v2"
)

func TestMigrateHealthCheck(t *testing.T) {
	src := `
job "example" {
  type = "service"

  group "example" {
    migrate {
      max_parallel     = 1
      health_check     = "task_states"
      min_healthy_time = "10s"
      healthy_deadline = "5m"
    }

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

func TestMigrateHealthCheckEnumCompletion(t *testing.T) {
	candidates := completionAtCursor(t, `
job "example" {
  group "example" {
    migrate {
      health_check = "__CURSOR__"
    }
  }
}
`)

	for _, value := range []string{"checks", "task_states"} {
		requireCandidate(t, candidates, value)
	}
}

func TestMigrateOldHealthChecksNameIsNotOffered(t *testing.T) {
	candidates := completionAtCursor(t, `
job "example" {
  group "example" {
    migrate {
      __CURSOR__
    }
  }
}
`)

	requireCandidate(t, candidates, "health_check")
	requireNoCandidate(t, candidates, "health_checks")

	src := `
job "example" {
  group "example" {
    migrate {
      health_checks = "task_states"
    }

    task "example" {
      driver = "docker"

      config {
        image = "redis:7"
      }
    }
  }
}
`

	requireDiagnostic(t, validateJobSource(t, src), hcl.DiagError,
		"Unexpected attribute", `An attribute named "health_checks" is not expected here`)
}

func TestVaultPoliciesIsDeprecated(t *testing.T) {
	testCases := []struct {
		name string
		body string
	}{
		{
			name: "job vault",
			body: `
  vault {
    policies = ["example"]
  }

  group "example" {
    task "example" {
      driver = "docker"

      config {
        image = "redis:7"
      }
    }
  }
`,
		},
		{
			name: "group vault",
			body: `
  group "example" {
    vault {
      policies = ["example"]
    }

    task "example" {
      driver = "docker"

      config {
        image = "redis:7"
      }
    }
  }
`,
		},
		{
			name: "task vault",
			body: `
  group "example" {
    task "example" {
      driver = "docker"

      config {
        image = "redis:7"
      }

      vault {
        policies = ["example"]
      }
    }
  }
`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			src := `job "example" {` + tc.body + "}\n"

			diags := validateJobSource(t, src)

			if errors := withSeverity(diags, hcl.DiagError); len(errors) != 0 {
				t.Fatalf("deprecated policies must not produce errors: %s", errors.Error())
			}

			requireDiagnostic(t, diags, hcl.DiagWarning, `"policies" is deprecated`, "role")
		})
	}
}

func TestTemplateVaultGraceIsDeprecated(t *testing.T) {
	src := `
job "example" {
  group "example" {
    task "example" {
      driver = "docker"

      config {
        image = "redis:7"
      }

      template {
        destination = "local/example.conf"
        data        = "key = value"
        vault_grace = "30s"
      }
    }
  }
}
`

	diags := validateJobSource(t, src)

	if errors := withSeverity(diags, hcl.DiagError); len(errors) != 0 {
		t.Fatalf("deprecated vault_grace must not produce errors: %s", errors.Error())
	}

	requireDiagnostic(t, diags, hcl.DiagWarning, `"vault_grace" is deprecated`, "no effect")
}
