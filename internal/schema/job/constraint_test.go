package job_test

import (
	"testing"

	"github.com/hashicorp/hcl/v2"
)

func TestConstraintSetContainsAllOperator(t *testing.T) {
	src := `
job "example" {
  group "example" {
    constraint {
      attribute = "${meta.rack}"
      operator  = "set_contains_all"
      value     = "rack-1,rack-2"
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

func TestConstraintIsSetDoesNotRequireValue(t *testing.T) {
	for _, operator := range []string{"is_set", "is_not_set"} {
		t.Run(operator, func(t *testing.T) {
			src := `
job "example" {
  group "example" {
    constraint {
      attribute = "${meta.rack}"
      operator  = "` + operator + `"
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
		})
	}
}

func TestConstraintOperatorCompletion(t *testing.T) {
	candidates := completionAtCursor(t, `
job "example" {
  group "example" {
    constraint {
      operator = "__CURSOR__"
    }
  }
}
`)

	for _, operator := range []string{
		"=", "!=", ">", ">=", "<", "<=",
		"distinct_hosts", "distinct_property", "regexp",
		"set_contains", "set_contains_all", "set_contains_any",
		"version", "semver", "is_set", "is_not_set",
	} {
		requireCandidate(t, candidates, operator)
	}
}

// TestConstraintShorthandIsSetNotModelled documents the parse probe behind
// SPEC-04: jobspec2 declares is_set and is_not_set in constraintSpec but
// decodeConstraint never reads them, so the shorthand form is ignored.
func TestConstraintShorthandIsSetNotModelled(t *testing.T) {
	src := `
job "example" {
  group "example" {
    constraint {
      attribute = "${meta.rack}"
      is_set    = "true"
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
		"Unexpected attribute", `An attribute named "is_set" is not expected here`)
}

func TestConstraintShorthandCompletion(t *testing.T) {
	candidates := completionAtCursor(t, `
job "example" {
  group "example" {
    constraint {
      __CURSOR__
    }
  }
}
`)

	for _, name := range []string{"attribute", "operator", "value", "distinct_hosts", "distinct_property", "set_contains", "set_contains_any", "regexp", "version", "semver"} {
		requireCandidate(t, candidates, name)
	}

	requireNoCandidate(t, candidates, "is_set")
	requireNoCandidate(t, candidates, "is_not_set")
	requireNoCandidate(t, candidates, "set_contains_all")
}
