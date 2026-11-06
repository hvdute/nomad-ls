package job_test

import (
	"testing"

	"github.com/hashicorp/hcl/v2"
)

func TestJobLevelTask(t *testing.T) {
	src := `
job "example" {
  datacenters = ["dc1"]

  task "redis" {
    driver = "docker"

    config {
      image = "redis:7"
    }

    resources {
      cpu    = 500
      memory = 256
    }
  }
}
`

	requireNoDiagnostics(t, validateJobSource(t, src))
}

func TestJobLevelTaskRequiresLabel(t *testing.T) {
	src := `
job "example" {
  task {
    driver = "docker"

    config {
      image = "redis:7"
    }
  }
}
`

	requireDiagnostic(t, validateJobSource(t, src), hcl.DiagError,
		`Not enough labels specified for "task"`, `All "task" blocks must have 1 label(s)`)
}

func TestVariableSimpleTypes(t *testing.T) {
	for name, typeExpr := range map[string]string{
		"string": "string",
		"number": "number",
		"bool":   "bool",
		"list":   "list(string)",
		"map":    "map(number)",
		"set":    "set(string)",
	} {
		t.Run(name, func(t *testing.T) {
			src := `
variable "example" {
  type    = ` + typeExpr + `
  default = null
}

job "example" {
  group "example" {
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

func TestVariableObjectTypes(t *testing.T) {
	testCases := map[string]string{
		"object": `
variable "example" {
  type = object({
    host = string
    port = number
  })

  default = {
    host = "localhost"
    port = 8080
  }
}
`,
		"object with optional attributes": `
variable "example" {
  type = object({
    host    = string
    port    = optional(number)
    enabled = optional(bool, true)
  })

  default = {
    host = "localhost"
  }
}
`,
		"tuple": `
variable "example" {
  type    = tuple([string, number])
  default = ["localhost", 8080]
}
`,
	}

	for name, variables := range testCases {
		t.Run(name, func(t *testing.T) {
			src := variables + `
job "example" {
  group "example" {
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

func TestVariablesBlock(t *testing.T) {
	src := `
variables {
  host    = "localhost"
  port    = 8080
  enabled = true
  tags    = ["a", "b"]
}

job "example" {
  group "example" {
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

func TestVariablesBlockIsUnique(t *testing.T) {
	src := `
variables {
  host = "localhost"
}

variables {
  port = 8080
}

job "example" {
  group "example" {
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
		`Too many blocks specified for "variables"`, `Only 1 block(s) are expected for "variables"`)
}
