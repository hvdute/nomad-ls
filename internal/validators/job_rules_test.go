package custom_validators_test

import (
	"strings"
	"testing"

	"github.com/hashicorp/hcl/v2"
)

// requireSummaryDiagnostic fails unless exactly one error diagnostic with the
// given summary contains the detail substring.
func requireSummaryDiagnostic(t *testing.T, diags hcl.Diagnostics, summary, detail string) {
	t.Helper()

	matches := ruleDiagnostics(withErrors(diags), summary)
	if len(matches) != 1 {
		t.Fatalf("want one %q diagnostic containing %q, got %d in:\n%s",
			summary, detail, len(matches), diags.Error())
	}
	if !strings.Contains(matches[0].Detail, detail) {
		t.Fatalf("want detail containing %q, got %q", detail, matches[0].Detail)
	}
}

func withErrors(diags hcl.Diagnostics) hcl.Diagnostics {
	var errors hcl.Diagnostics
	for _, diag := range diags {
		if diag.Severity == hcl.DiagError {
			errors = append(errors, diag)
		}
	}

	return errors
}

func ruleDiagnostics(diags hcl.Diagnostics, summary string) hcl.Diagnostics {
	var matches hcl.Diagnostics
	for _, diag := range diags {
		if diag.Summary == summary {
			matches = append(matches, diag)
		}
	}

	return matches
}

func requireRuleError(t *testing.T, src, summary, detail string) {
	t.Helper()

	diags := ruleDiagnostics(validateJobSource(t, src), summary)
	if len(diags) != 1 {
		t.Fatalf("want one %q diagnostic containing %q, got %d in:\n%s",
			summary, detail, len(diags), diags.Error())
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

func requireNoRuleError(t *testing.T, src, summary string) {
	t.Helper()

	diags := ruleDiagnostics(validateJobSource(t, src), summary)
	if len(diags) != 0 {
		t.Fatalf("unexpected %q diagnostics:\n%s", summary, diags.Error())
	}
}

func TestJobRules_TemplateSourceOrData(t *testing.T) {
	const summary = `Invalid "template" block`

	both := `
job "example" {
  group "example" {
    task "example" {
      driver = "exec"

      config {
        command = "/bin/echo"
      }

      template {
        source      = "app.conf.tpl"
        data        = "key = value"
        destination = "local/app.conf"
      }
    }
  }
}`
	requireRuleError(t, both, summary, "exactly one of `source` or `data`, not both")

	neither := `
job "example" {
  group "example" {
    task "example" {
      driver = "exec"

      config {
        command = "/bin/echo"
      }

      template {
        destination = "local/app.conf"
      }
    }
  }
}`
	requireRuleError(t, neither, summary, "must set one of `source` or `data`")

	valid := `
job "example" {
  group "example" {
    task "example" {
      driver = "exec"

      config {
        command = "/bin/echo"
      }

      template {
        source      = "app.conf.tpl"
        destination = "local/app.conf"
      }
    }
  }
}`
	requireNoRuleError(t, valid, summary)
}

func TestJobRules_TemplateScriptChangeModeRequiresCommand(t *testing.T) {
	const summary = `Invalid "template" block`

	missing := `
job "example" {
  group "example" {
    task "example" {
      driver = "exec"

      config {
        command = "/bin/echo"
      }

      template {
        source      = "app.conf.tpl"
        destination = "local/app.conf"
        change_mode = "script"

        change_script {
          timeout = "5s"
        }
      }
    }
  }
}`
	requireRuleError(t, missing, summary, "requires a `change_script` block with a `command` attribute")

	valid := `
job "example" {
  group "example" {
    task "example" {
      driver = "exec"

      config {
        command = "/bin/echo"
      }

      template {
        source      = "app.conf.tpl"
        destination = "local/app.conf"
        change_mode = "script"

        change_script {
          command = "/bin/true"
        }
      }
    }
  }
}`
	requireNoRuleError(t, valid, summary)
}

func TestJobRules_VolumePerAllocAndStickyAreExclusive(t *testing.T) {
	const summary = `Invalid "volume" block`

	conflict := `
job "example" {
  group "example" {
    volume "data" {
      type      = "csi"
      source    = "example"
      per_alloc = true
      sticky    = true

      access_mode     = "single-node-writer"
      attachment_mode = "file-system"
    }

    task "example" {
      driver = "exec"
    }
  }
}`
	requireRuleError(t, conflict, summary, "`per_alloc` and `sticky` cannot both be true")

	valid := `
job "example" {
  group "example" {
    volume "data" {
      type            = "csi"
      source          = "example"
      per_alloc       = true
      access_mode     = "single-node-writer"
      attachment_mode = "file-system"
    }

    task "example" {
      driver = "exec"
    }
  }
}`
	requireNoRuleError(t, valid, summary)
}

func TestJobRules_CSIVolumeRequiresModes(t *testing.T) {
	const summary = `Invalid "volume" block`

	missing := `
job "example" {
  group "example" {
    volume "data" {
      type   = "csi"
      source = "example"
    }

    task "example" {
      driver = "exec"
    }
  }
}`
	diags := ruleDiagnostics(validateJobSource(t, missing), summary)
	if len(diags) != 2 {
		t.Fatalf("want two diagnostics for access_mode and attachment_mode, got %d in:\n%s", len(diags), diags.Error())
	}

	valid := `
job "example" {
  group "example" {
    volume "data" {
      type            = "csi"
      source          = "example"
      access_mode     = "single-node-writer"
      attachment_mode = "file-system"
    }

    task "example" {
      driver = "exec"
    }
  }
}`
	requireNoRuleError(t, valid, summary)
}

// Nomad's VolumeRequest.Validate accepts access_mode for host volumes and only
// rejects the CSI-only modes, so a host volume with a host access mode must stay
// clean.
func TestJobRules_HostVolumeAcceptsHostAccessModes(t *testing.T) {
	const summary = `Invalid "volume" block`

	for _, mode := range []string{
		"single-node-writer",
		"single-node-single-writer",
		"single-node-multi-writer",
	} {
		src := `
job "example" {
  group "example" {
    volume "data" {
      type        = "host"
      source      = "example"
      access_mode = "` + mode + `"
    }

    task "example" {
      driver = "exec"
    }
  }
}`
		requireNoRuleError(t, src, summary)
	}

	// single-node-reader-only is valid as long as the volume is read-only.
	readOnly := `
job "example" {
  group "example" {
    volume "data" {
      type        = "host"
      source      = "example"
      read_only   = true
      access_mode = "single-node-reader-only"
    }

    task "example" {
      driver = "exec"
    }
  }
}`
	requireNoRuleError(t, readOnly, summary)

	// attachment_mode is ignored by Nomad for host volumes.
	withAttachmentMode := `
job "example" {
  group "example" {
    volume "data" {
      type            = "host"
      source          = "example"
      access_mode     = "single-node-writer"
      attachment_mode = "file-system"
    }

    task "example" {
      driver = "exec"
    }
  }
}`
	requireNoRuleError(t, withAttachmentMode, summary)
}

func TestJobRules_HostVolumeRejectsCSIAccessModes(t *testing.T) {
	const summary = `Invalid "volume" block`

	src := `
job "example" {
  group "example" {
    volume "data" {
      type        = "host"
      source      = "example"
      access_mode = "multi-node-reader-only"
    }

    task "example" {
      driver = "exec"
    }
  }
}`
	requireRuleError(t, src, summary, "is a CSI-only access mode")
}

func TestJobRules_HostVolumeReaderOnlyRequiresReadOnly(t *testing.T) {
	const summary = `Invalid "volume" block`

	src := `
job "example" {
  group "example" {
    volume "data" {
      type        = "host"
      source      = "example"
      access_mode = "single-node-reader-only"
    }

    task "example" {
      driver = "exec"
    }
  }
}`
	requireRuleError(t, src, summary, "requires `read_only = true`")
}

func TestJobRules_DisconnectDurationsAreExclusive(t *testing.T) {
	const summary = `Invalid "disconnect" block`

	conflict := `
job "example" {
  group "example" {
    disconnect {
      lost_after           = "5m"
      stop_on_client_after = "10m"
    }

    task "example" {
      driver = "exec"
    }
  }
}`
	requireRuleError(t, conflict, summary, "`lost_after` and `stop_on_client_after` cannot be set")

	valid := `
job "example" {
  group "example" {
    disconnect {
      lost_after = "5m"
    }

    task "example" {
      driver = "exec"
    }
  }
}`
	requireNoRuleError(t, valid, summary)
}

func TestJobRules_ResourcesCPUAndCoresAreExclusive(t *testing.T) {
	const summary = `Invalid "resources" block`

	conflict := `
job "example" {
  group "example" {
    task "example" {
      driver = "exec"

      resources {
        cpu    = 500
        cores  = 2
        memory = 256
      }
    }
  }
}`
	requireRuleError(t, conflict, summary, "`cpu` and `cores` cannot be set")

	valid := `
job "example" {
  group "example" {
    task "example" {
      driver = "exec"

      resources {
        cores  = 2
        memory = 256
      }
    }
  }
}`
	requireNoRuleError(t, valid, summary)
}

func TestJobRules_MaxRunDurationRequiresBatchJob(t *testing.T) {
	const summary = `Invalid "group" block`

	serviceType := `
job "example" {
  type = "service"

  group "example" {
    max_run_duration = "1h"

    task "example" {
      driver = "exec"
    }
  }
}`
	requireRuleError(t, serviceType, summary, "only valid for `batch` and `sysbatch` jobs")

	defaultType := `
job "example" {
  group "example" {
    max_run_duration = "1h"

    task "example" {
      driver = "exec"
    }
  }
}`
	requireRuleError(t, defaultType, summary, `this job has type "service"`)

	batch := `
job "example" {
  type = "batch"

  group "example" {
    max_run_duration = "1h"

    task "example" {
      driver = "exec"
    }
  }
}`
	requireNoRuleError(t, batch, summary)

	dynamic := `
job "example" {
  type = var.type

  group "example" {
    max_run_duration = "1h"

    task "example" {
      driver = "exec"
    }
  }
}`
	requireNoRuleError(t, dynamic, summary)
}

func TestJobRules_CheckRequirements(t *testing.T) {
	const summary = `Invalid "check" block`

	httpWithoutPath := `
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
        interval = "10s"
        timeout  = "2s"
      }
    }

    task "example" {
      driver = "exec"
    }
  }
}`
	requireRuleError(t, httpWithoutPath, summary, "An HTTP check requires a `path` attribute")

	scriptWithoutCommand := `
job "example" {
  group "example" {
    service {
      name = "example"

      check {
        type     = "script"
        interval = "10s"
        timeout  = "2s"
      }
    }

    task "example" {
      driver = "exec"
    }
  }
}`
	requireRuleError(t, scriptWithoutCommand, summary, "A script check requires a `command` attribute")

	grpcWithoutPort := `
job "example" {
  group "example" {
    service {
      name = "example"

      check {
        type     = "grpc"
        interval = "10s"
        timeout  = "2s"
      }
    }

    task "example" {
      driver = "exec"
    }
  }
}`
	requireRuleError(t, grpcWithoutPort, summary, `A "grpc" check requires a `+"`port`")

	valid := `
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
        path     = "/"
        interval = "10s"
        timeout  = "2s"
      }
    }

    task "example" {
      driver = "exec"
    }
  }
}`
	requireNoRuleError(t, valid, summary)
}

func TestJobRules_CheckExposeRequirements(t *testing.T) {
	const summary = `Invalid "check" block`

	wrongType := `
job "example" {
  group "example" {
    service {
      name = "example"
      port = "http"

      check {
        type     = "tcp"
        port     = "http"
        expose   = true
        name     = "example"
        interval = "10s"
        timeout  = "2s"
      }
    }

    task "example" {
      driver = "exec"
    }
  }
}`
	requireRuleError(t, wrongType, summary, "`expose` requires an `http` or `grpc` check")

	missingName := `
job "example" {
  group "example" {
    service {
      name = "example"
      port = "http"

      check {
        type     = "http"
        path     = "/"
        port     = "http"
        expose   = true
        interval = "10s"
        timeout  = "2s"
      }
    }

    task "example" {
      driver = "exec"
    }
  }
}`
	requireRuleError(t, missingName, summary, "`expose` requires the check to have a `name`")

	valid := `
job "example" {
  group "example" {
    service {
      name = "example"
      port = "http"

      check {
        type     = "http"
        path     = "/"
        port     = "http"
        expose   = true
        name     = "example"
        interval = "10s"
        timeout  = "2s"
      }
    }

    task "example" {
      driver = "exec"
    }
  }
}`
	requireNoRuleError(t, valid, summary)
}

func TestJobRules_DuplicateBlockLabels(t *testing.T) {
	const summary = "Duplicate block label"

	duplicateGroups := `
job "example" {
  group "cache" {
    task "example" {
      driver = "exec"
    }
  }

  group "cache" {
    task "example" {
      driver = "exec"
    }
  }
}`
	requireRuleError(t, duplicateGroups, summary, `Two "group" blocks are named "cache"`)

	duplicateTasks := `
job "example" {
  group "example" {
    task "web" {
      driver = "exec"
    }

    task "web" {
      driver = "exec"
    }
  }
}`
	requireRuleError(t, duplicateTasks, summary, `Two "task" blocks are named "web"`)

	duplicateVolumes := `
job "example" {
  group "example" {
    volume "data" {
      type            = "csi"
      source          = "first"
      access_mode     = "single-node-writer"
      attachment_mode = "file-system"
    }

    volume "data" {
      type            = "csi"
      source          = "second"
      access_mode     = "single-node-writer"
      attachment_mode = "file-system"
    }

    task "example" {
      driver = "exec"
    }
  }
}`
	requireRuleError(t, duplicateVolumes, summary, `Two "volume" blocks are named "data"`)

	valid := `
job "example" {
  group "cache" {
    task "web" {
      driver = "exec"
    }
  }

  group "worker" {
    task "web" {
      driver = "exec"
    }
  }
}`
	requireNoRuleError(t, valid, summary)
}

func TestJobRules_TaskDriverAndLabel(t *testing.T) {
	missingDriver := `
job "example" {
  group "example" {
    task "example" {
    }
  }
}`
	diags := validateJobSource(t, missingDriver)
	requireSummaryDiagnostic(t, diags, `Required attribute "driver" not specified`, "required here")

	missingLabel := `
job "example" {
  group "example" {
    task {
      driver = "exec"
    }
  }
}`
	diags = validateJobSource(t, missingLabel)
	requireSummaryDiagnostic(t, diags, `Not enough labels specified for "task"`, `All "task" blocks must have 1 label(s)`)
}
