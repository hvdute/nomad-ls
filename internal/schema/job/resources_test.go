package job_test

import (
	"testing"

	"github.com/hashicorp/hcl/v2"
)

func TestResourcesSecrets(t *testing.T) {
	src := `
job "example" {
  group "example" {
    task "example" {
      driver = "docker"

      config {
        image = "redis:7"
      }

      resources {
        cpu     = 500
        memory  = 256
        secrets = 64

        device "nvidia/gpu" {
          count = 1

          constraint {
            attribute = "${device.attr.memory}"
            operator  = ">="
            value     = "4 GiB"
          }
        }
      }
    }
  }
}
`

	requireNoDiagnostics(t, validateJobSource(t, src))
}

func TestResourcesDeprecatedFields(t *testing.T) {
	src := `
job "example" {
  group "example" {
    task "example" {
      driver = "docker"

      config {
        image = "redis:7"
      }

      resources {
        disk = 1024
        iops = 10

        network {
          mode = "bridge"
        }
      }
    }
  }
}
`

	diags := validateJobSource(t, src)

	if errors := withSeverity(diags, hcl.DiagError); len(errors) != 0 {
		t.Fatalf("deprecated fields must not produce errors: %s", errors.Error())
	}

	requireDiagnostic(t, diags, hcl.DiagWarning, `"disk" is deprecated`, "ephemeral_disk")
	requireDiagnostic(t, diags, hcl.DiagWarning, `"iops" is deprecated`, "Deprecated")
	requireDiagnostic(t, diags, hcl.DiagWarning, `"network" is deprecated`, "group")
}

func TestResourcesSecretIsNotAnAttribute(t *testing.T) {
	src := `
job "example" {
  group "example" {
    task "example" {
      driver = "docker"

      config {
        image = "redis:7"
      }

      resources {
        secret = 64
      }
    }
  }
}
`

	requireDiagnostic(t, validateJobSource(t, src), hcl.DiagError,
		"Unexpected attribute", `An attribute named "secret" is not expected here`)
}

func TestResourcesDeviceLabel(t *testing.T) {
	src := `
job "example" {
  group "example" {
    task "example" {
      driver = "docker"

      config {
        image = "redis:7"
      }

      resources {
        device "nvidia/gpu" {
          count = 1

          constraint {
            attribute = "${device.attr.memory}"
            operator  = ">="
            value     = "4 GiB"
          }
        }
      }
    }
  }
}
`

	requireNoDiagnostics(t, validateJobSource(t, src))
}
