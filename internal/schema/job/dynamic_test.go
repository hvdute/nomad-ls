package job_test

import "testing"

func TestDynamicGroup(t *testing.T) {
	src := `
job "example" {
  dynamic "group" {
    for_each = ["cache", "api"]
    labels   = [group.value]

    content {
      task "server" {
        driver = "docker"

        config {
          image = "redis:7"
        }
      }
    }
  }
}
`

	requireNoDiagnostics(t, validateJobSource(t, src))
}

func TestDynamicService(t *testing.T) {
	src := `
job "example" {
  group "example" {
    network {
      port "http" {
        to = 8080
      }
    }

    dynamic "service" {
      for_each = [1]

      content {
        name = "example"
        port = "http"
      }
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

func TestDynamicEnv(t *testing.T) {
	src := `
job "example" {
  group "example" {
    task "example" {
      driver = "docker"

      dynamic "env" {
        for_each = { LOG_LEVEL = "debug" }

        content {
          LOG_FORMAT = "json"
        }
      }

      config {
        image = "redis:7"
      }
    }
  }
}
`

	requireNoDiagnostics(t, validateJobSource(t, src))
}

func TestDynamicBlockCompletion(t *testing.T) {
	candidates := completionAtCursor(t, `
job "example" {
  group "example" {
    dynamic "service" {
      for_each = [1]

      content {
        __CURSOR__
      }
    }
  }
}
`)

	for _, name := range []string{"name", "port", "tags", "check"} {
		requireCandidate(t, candidates, name)
	}
}
