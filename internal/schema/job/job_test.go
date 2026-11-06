package job_test

import (
	"testing"

	"github.com/hashicorp/hcl-lang/schema"
	"github.com/hashicorp/hcl/v2"
	"github.com/loczek/nomad-ls/internal/schema/job"
	"github.com/zclconf/go-cty/cty"
)

func TestJobRemovedTokens(t *testing.T) {
	for _, attr := range []string{"vault_token", "consul_token"} {
		t.Run(attr, func(t *testing.T) {
			src := `
job "example" {
  ` + attr + ` = "secret"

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
				"Unexpected attribute", `An attribute named "`+attr+`" is not expected here`)
		})
	}
}

func TestJobUIBlock(t *testing.T) {
	src := `
job "example" {
  ui {
    description = "Example **job**"

    link {
      label = "Documentation"
      url   = "https://example.com"
    }
  }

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

func TestJobUILinkRejectsUnknownAttributes(t *testing.T) {
	src := `
job "example" {
  ui {
    link {
      label = "Documentation"
      url   = "https://example.com"
      icon  = "book"
    }
  }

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
		"Unexpected attribute", `An attribute named "icon" is not expected here`)
}

func TestArtifactChownAndInsecure(t *testing.T) {
	src := `
job "example" {
  group "example" {
    task "example" {
      driver = "docker"

      config {
        image = "redis:7"
      }

      artifact {
        source   = "https://example.com/file.tar.gz"
        chown    = true
        insecure = false
      }
    }
  }
}
`

	requireNoDiagnostics(t, validateJobSource(t, src))
}

func TestSpreadTargetRejectsValueAttribute(t *testing.T) {
	src := `
job "example" {
  group "example" {
    spread {
      attribute = "${node.datacenter}"

      target "dc1" {
        percent = 100
        value   = "dc1"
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

	requireDiagnostic(t, validateJobSource(t, src), hcl.DiagError,
		"Unexpected attribute", `An attribute named "value" is not expected here`)
}

func TestMultiregionBlock(t *testing.T) {
	src := `
job "example" {
  multiregion {
    strategy {
      max_parallel = 1
      on_failure   = "fail_all"
    }

    region "east" {
      count = 1
    }

    region "west" {
      count = 2
    }
  }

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

func TestMultiregionRegionRequiresLabel(t *testing.T) {
	src := `
job "example" {
  multiregion {
    region {
      count = 1
    }
  }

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
		`Not enough labels specified for "region"`, `All "region" blocks must have 1 label(s)`)
}

func TestMultiregionOnFailureCompletion(t *testing.T) {
	candidates := completionAtCursor(t, `
job "example" {
  multiregion {
    strategy {
      on_failure = "__CURSOR__"
    }
  }
}
`)

	for _, value := range []string{"fail_all", "fail_local"} {
		requireCandidate(t, candidates, value)
	}
}

func TestPeriodicCron(t *testing.T) {
	src := `
job "example" {
  type = "batch"

  periodic {
    cron             = "*/5 * * * *"
    prohibit_overlap = true
  }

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

	diags := validateJobSource(t, src)

	if errors := withSeverity(diags, hcl.DiagError); len(errors) != 0 {
		t.Fatalf("deprecated cron must not produce errors: %s", errors.Error())
	}

	requireDiagnostic(t, diags, hcl.DiagWarning, `"cron" is deprecated`, "crons")
}

func TestPeriodicCrons(t *testing.T) {
	src := `
job "example" {
  type = "batch"

  periodic {
    crons            = ["*/5 * * * *", "@daily"]
    prohibit_overlap = true
  }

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

func TestScalingNumbers(t *testing.T) {
	src := `
job "example" {
  group "example" {
    scaling {
      min     = 1
      max     = 5
      enabled = true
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

func TestSchemaTypes(t *testing.T) {
	testCases := []struct {
		name string
		attr *schema.AttributeSchema
		want cty.Type
	}{
		{name: "artifact.chown", attr: job.ArtifactSchema.Attributes["chown"], want: cty.Bool},
		{name: "artifact.insecure", attr: job.ArtifactSchema.Attributes["insecure"], want: cty.Bool},
		{name: "multiregion.strategy.on_failure", attr: job.StrategySchema.Attributes["on_failure"], want: cty.String},
		{name: "periodic.cron", attr: job.PeriodicSchema.Attributes["cron"], want: cty.String},
		{name: "periodic.crons", attr: job.PeriodicSchema.Attributes["crons"], want: cty.List(cty.String)},
		{name: "scaling.min", attr: job.ScalingSchema.Attributes["min"], want: cty.Number},
		{name: "scaling.max", attr: job.ScalingSchema.Attributes["max"], want: cty.Number},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.attr == nil {
				t.Fatalf("%s is not modelled", tc.name)
			}

			constraint, ok := tc.attr.Constraint.(schema.TypeAwareConstraint)
			if !ok {
				t.Fatalf("%s constraint is not type aware", tc.name)
			}

			got, ok := constraint.ConstraintType()
			if !ok {
				t.Fatalf("%s constraint has no type", tc.name)
			}

			if !got.Equals(tc.want) {
				t.Fatalf("%s type is %s, want %s", tc.name, got.FriendlyName(), tc.want.FriendlyName())
			}
		})
	}
}

func TestUISchemaDescriptionNotDeprecated(t *testing.T) {
	description := job.UISchema.Attributes["description"]
	if description == nil {
		t.Fatal("ui.description is not modelled")
	}
	if description.IsDeprecated {
		t.Fatal("ui.description must not be deprecated")
	}

	link := job.LinkSchema
	if link.Attributes["label"] == nil || link.Attributes["url"] == nil {
		t.Fatalf("ui.link must model label and url, got %v", link.Attributes)
	}
	if link.AnyAttribute != nil {
		t.Fatal("ui.link must not accept arbitrary attributes")
	}
}
