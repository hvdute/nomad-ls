package custom_validators_test

import (
	"strings"
	"testing"

	"github.com/hashicorp/hcl/v2"
)

// valueDiagnostics returns the diagnostics reported by the allowed-values
// validator.
func valueDiagnostics(diags hcl.Diagnostics) hcl.Diagnostics {
	var matches hcl.Diagnostics
	for _, diag := range diags {
		if diag.Summary == "Invalid attribute value" {
			matches = append(matches, diag)
		}
	}

	return matches
}

func requireValueError(t *testing.T, src, detail string) {
	t.Helper()

	diags := valueDiagnostics(validateJobSource(t, src))
	if len(diags) != 1 {
		t.Fatalf("want one value diagnostic containing %q, got %d in:\n%s", detail, len(diags), diags.Error())
	}
	if !strings.Contains(diags[0].Detail, detail) {
		t.Fatalf("want detail containing %q, got %q", detail, diags[0].Detail)
	}
	if diags[0].Severity != hcl.DiagError {
		t.Fatalf("want error severity, got %v", diags[0].Severity)
	}
	if diags[0].Subject == nil {
		t.Fatal("want diagnostic subject range")
	}
}

func requireNoValueError(t *testing.T, src string) {
	t.Helper()

	diags := valueDiagnostics(validateJobSource(t, src))
	if len(diags) != 0 {
		t.Fatalf("unexpected value diagnostics:\n%s", diags.Error())
	}
}

func TestAllowedValues_AcceptsEnumMembers(t *testing.T) {
	cases := map[string]string{
		"job type": `
job "example" {
  type = "batch"
}`,
		"check address mode": `
job "example" {
  group "example" {
    service {
      check {
        type          = "http"
        address_mode  = "alloc"
        interval      = "5s"
        timeout       = "1s"
        path          = "/"
      }
    }
  }
}`,
		"bool enum of one": `
job "example" {
  periodic {
    prohibit_overlap = true
  }
}`,
	}

	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			requireNoValueError(t, src)
		})
	}
}

func TestAllowedValues_RejectsUnknownValues(t *testing.T) {
	cases := []struct {
		name   string
		src    string
		detail string
	}{
		{
			name: "job type",
			src: `
job "example" {
  type = "services"
}`,
			detail: `Incorrect value for attribute "type": "services" is not one of`,
		},
		{
			name: "check initial status",
			src: `
job "example" {
  group "example" {
    service {
      check {
        type           = "http"
        interval       = "5s"
        timeout        = "1s"
        path           = "/"
        initial_status = "bad"
      }
    }
  }
}`,
			detail: `Incorrect value for attribute "initial_status": "bad" is not one of`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			requireValueError(t, tc.src, tc.detail)
		})
	}
}

func TestAllowedValues_SkipsExpressions(t *testing.T) {
	cases := map[string]string{
		"variable reference": `
job "example" {
  type = var.type
}`,
		"local reference": `
job "example" {
  type = local.type
}`,
		"interpolation": `
job "example" {
  type = "${var.type}"
}`,
		"concatenation": `
job "example" {
  type = "ser" + "vice"
}`,
		"conditional": `
job "example" {
  type = var.batch ? "batch" : "service"
}`,
		"null": `
job "example" {
  type = null
}`,
	}

	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			requireNoValueError(t, src)
		})
	}
}

func TestAllowedValues_AcceptsPrefixPattern(t *testing.T) {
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
}`

	requireNoValueError(t, src)
}

func TestAllowedValues_RejectsUnknownPrefixPattern(t *testing.T) {
	src := `
job "example" {
  group "example" {
    network {
      mode = "other/mynetwork"
    }
  }
}`

	requireValueError(t, src, `Incorrect value for attribute "mode": "other/mynetwork" is not one of`)
}

func TestAllowedValues_IgnoresNonEnumAttributes(t *testing.T) {
	src := `
job "example" {
  name = "anything goes"
}`
	requireNoValueError(t, src)
}

func TestAllowedValues_DoesNotDuplicateTypeErrors(t *testing.T) {
	src := `
job "example" {
  type = 42
}`

	diags := validateJobSource(t, src)
	if len(typeDiagnostics(diags)) != 1 {
		t.Fatalf("want one type diagnostic, got:\n%s", diags.Error())
	}
	if len(valueDiagnostics(diags)) != 0 {
		t.Fatalf("want no value diagnostic, got:\n%s", diags.Error())
	}
}
