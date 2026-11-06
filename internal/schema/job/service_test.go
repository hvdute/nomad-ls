package job_test

import "testing"

func TestServiceCheckWithHeader(t *testing.T) {
	src := `
job "example" {
  group "example" {
    network {
      port "http" {
        to = 8080
      }
    }

    service {
      name = "example"
      port = "http"

      check {
        type     = "http"
        path     = "/health"
        interval = "10s"
        timeout  = "2s"
        advertise = "10.0.0.1"
        notes     = "internal health check"

        header {
          Authorization = ["Basic ZXhhbXBsZQ=="]
          X-Custom      = ["one", "two"]
        }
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

func TestServiceCheckRestartBlock(t *testing.T) {
	src := `
job "example" {
  group "example" {
    network {
      port "http" {
        to = 8080
      }
    }

    service {
      name = "example"
      port = "http"

      check_restart {
        limit = 3
        grace = "90s"
      }

      check {
        type     = "http"
        path     = "/health"
        interval = "10s"
        timeout  = "2s"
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

func TestServiceEnumCompletion(t *testing.T) {
	testCases := []struct {
		name   string
		field  string
		parent string
		body   string
		values []string
	}{
		{
			name:   "check type",
			field:  "type",
			parent: "service",
			body:   "check",
			values: []string{"grpc", "http", "script", "tcp"},
		},
		{
			name:   "check protocol",
			field:  "protocol",
			parent: "service",
			body:   "check",
			values: []string{"http", "https"},
		},
		{
			name:   "check address_mode",
			field:  "address_mode",
			parent: "service",
			body:   "check",
			values: []string{"host", "alloc", "alloc_ipv6", "driver"},
		},
		{
			name:   "check initial_status",
			field:  "initial_status",
			parent: "service",
			body:   "check",
			values: []string{"passing", "warning", "critical"},
		},
		{
			name:   "check on_update",
			field:  "on_update",
			parent: "service",
			body:   "check",
			values: []string{"require_healthy", "ignore_warnings", "ignore"},
		},
		{
			name:   "service address_mode",
			field:  "address_mode",
			body:   "service",
			values: []string{"auto", "host", "alloc", "alloc_ipv6", "driver"},
		},
		{
			name:   "service on_update",
			field:  "on_update",
			body:   "service",
			values: []string{"require_healthy", "ignore_warnings", "ignore"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			parent := ""
			if tc.parent != "" {
				parent = tc.parent + " {"
			}
			parentClose := ""
			if tc.parent != "" {
				parentClose = "}"
			}

			src := `
job "example" {
  group "example" {
    ` + parent + `
      ` + tc.body + ` {
        ` + tc.field + ` = "__CURSOR__"
      }
    ` + parentClose + `
  }
}
`
			candidates := completionAtCursor(t, src)

			for _, value := range tc.values {
				requireCandidate(t, candidates, value)
			}
		})
	}
}

func TestServiceCheckBodyCompletion(t *testing.T) {
	candidates := completionAtCursor(t, `
job "example" {
  group "example" {
    service {
      check {
        __CURSOR__
      }
    }
  }
}
`)

	for _, name := range []string{"header", "advertise", "notes", "type", "protocol", "check_restart"} {
		requireCandidate(t, candidates, name)
	}
}

func TestServiceBodyCompletion(t *testing.T) {
	candidates := completionAtCursor(t, `
job "example" {
  group "example" {
    service {
      __CURSOR__
    }
  }
}
`)

	for _, name := range []string{"check", "check_restart", "address_mode", "on_update"} {
		requireCandidate(t, candidates, name)
	}
}
