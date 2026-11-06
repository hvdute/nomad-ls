package job_test

import (
	"testing"

	"github.com/hashicorp/hcl/v2"
)

func TestNetworkBlock(t *testing.T) {
	src := `
job "example" {
  group "example" {
    network {
      mode     = "bridge"
      hostname = "example"

      port "http" {
        static = 8080
        to     = 8000
      }

      dns {
        servers  = ["1.1.1.1"]
        searches = ["example.com"]
        options  = ["ndots:1"]
      }

      cni {
        args = {
          foo = "bar"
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

func TestNetworkUndocumentedFields(t *testing.T) {
	src := `
job "example" {
  group "example" {
    network {
      mode   = "host"
      device = "eth0"
      cidr   = "10.0.0.0/8"
      ip     = "10.0.0.10"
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

func TestNetworkModeAcceptsCNIPattern(t *testing.T) {
	src := `
job "example" {
  group "example" {
    network {
      mode = "cni/mynetwork"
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

func TestNetworkImagePullTimeoutIsNotAnAttribute(t *testing.T) {
	src := `
job "example" {
  group "example" {
    network {
      image_pull_timeout = "5m"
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
		"Unexpected attribute", `An attribute named "image_pull_timeout" is not expected here`)
}

func TestNetworkModeCompletion(t *testing.T) {
	candidates := completionAtCursor(t, `
job "example" {
  group "example" {
    network {
      mode = "__CURSOR__"
    }
  }
}
`)

	for _, mode := range []string{"host", "bridge", "none"} {
		requireCandidate(t, candidates, mode)
	}
}

func TestNetworkBodyCompletion(t *testing.T) {
	candidates := completionAtCursor(t, `
job "example" {
  group "example" {
    network {
      __CURSOR__
    }
  }
}
`)

	for _, name := range []string{"mode", "hostname", "device", "cidr", "ip", "port", "dns", "cni"} {
		requireCandidate(t, candidates, name)
	}

	requireNoCandidate(t, candidates, "image_pull_timeout")
}
