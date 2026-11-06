package job_test

import (
	"strings"
	"testing"

	"github.com/hashicorp/hcl-lang/schema"
	"github.com/loczek/nomad-ls/internal/schema/job"
)

type enumCase struct {
	name   string
	field  string
	parent []string
	values []string
}

func enumCases() []enumCase {
	return []enumCase{
		{
			name:   "job type",
			field:  "type",
			parent: []string{},
			values: []string{"service", "system", "batch", "sysbatch"},
		},
		{
			name:   "restart mode",
			field:  "mode",
			parent: []string{"group", "restart"},
			values: []string{"fail", "delay"},
		},
		{
			name:   "reschedule delay_function",
			field:  "delay_function",
			parent: []string{"group", "reschedule"},
			values: []string{"constant", "exponential", "fibonacci"},
		},
		{
			name:   "update health_check",
			field:  "health_check",
			parent: []string{"group", "update"},
			values: []string{"checks", "task_states", "manual"},
		},
		{
			name:   "lifecycle hook",
			field:  "hook",
			parent: []string{"group", "task", "lifecycle"},
			values: []string{"prestart", "poststart", "poststop"},
		},
		{
			name:   "template change_mode",
			field:  "change_mode",
			parent: []string{"group", "task", "template"},
			values: []string{"noop", "restart", "signal", "script"},
		},
		{
			name:   "vault change_mode",
			field:  "change_mode",
			parent: []string{"group", "task", "vault"},
			values: []string{"noop", "restart", "signal"},
		},
		{
			name:   "identity change_mode",
			field:  "change_mode",
			parent: []string{"group", "task", "identity"},
			values: []string{"noop", "restart", "signal"},
		},
		{
			name:   "artifact mode",
			field:  "mode",
			parent: []string{"group", "task", "artifact"},
			values: []string{"any", "file", "dir"},
		},
		{
			name:   "csi_plugin type",
			field:  "type",
			parent: []string{"group", "task", "csi_plugin"},
			values: []string{"node", "controller", "monolith"},
		},
		{
			name:   "volume access_mode",
			field:  "access_mode",
			parent: []string{"group", "volume"},
			values: []string{
				"single-node-reader-only",
				"single-node-writer",
				"multi-node-reader-only",
				"multi-node-single-writer",
				"multi-node-multi-writer",
				"single-node-single-writer",
				"single-node-multi-writer",
			},
		},
		{
			name:   "volume attachment_mode",
			field:  "attachment_mode",
			parent: []string{"group", "volume"},
			values: []string{"file-system", "block-device"},
		},
	}
}

func TestEnumCompletion(t *testing.T) {
	for _, tc := range enumCases() {
		t.Run(tc.name, func(t *testing.T) {
			open := ""
			close := ""
			for _, block := range tc.parent {
				open += block + " {\n"
				close += "}\n"
			}

			src := `
job "example" {
  ` + open + tc.field + ` = "__CURSOR__"
    ` + close + `
}
`
			candidates := completionAtCursor(t, src)

			for _, value := range tc.values {
				requireCandidate(t, candidates, value)
			}
		})
	}
}

func TestEnumHoverListsValues(t *testing.T) {
	for _, tc := range append(enumCases(), enumCase{
		name:   "migrate health_check",
		field:  "health_check",
		parent: []string{"group", "migrate"},
		values: []string{"checks", "task_states"},
	}, enumCase{
		name:   "network mode",
		field:  "mode",
		parent: []string{"group", "network"},
		values: []string{"host", "bridge", "none"},
	}) {
		t.Run(tc.name, func(t *testing.T) {
			body := schemaForPath(t, tc.parent)
			attribute, ok := body.Attributes[tc.field]
			if !ok {
				t.Fatalf("%s is not modelled", tc.field)
			}

			description := attribute.Description.Value
			for _, value := range tc.values {
				if !strings.Contains(description, value) {
					t.Errorf("description does not mention %q: %s", value, description)
				}
			}
		})
	}
}

func TestEnumAcceptsExpressions(t *testing.T) {
	testCases := []string{
		`
job "example" {
  type = var.job_type

  group "example" {
    task "example" {
      driver = "docker"

      config {
        image = "redis:7"
      }
    }
  }
}
`,
		`
job "example" {
  group "example" {
    restart {
      mode = var.restart_mode
    }

    task "example" {
      driver = "docker"

      config {
        image = "redis:7"
      }
    }
  }
}
`,
	}

	for _, src := range testCases {
		if diags := validateJobSource(t, src); diags.HasErrors() {
			t.Fatalf("expression rejected: %s", diags.Error())
		}
	}
}

func schemaForPath(t *testing.T, path []string) *schema.BodySchema {
	t.Helper()

	body := job.JobSchema
	for _, block := range path {
		blockSchema, ok := body.Blocks[block]
		if !ok {
			t.Fatalf("block %q is not modelled under %v", block, path)
		}
		body = blockSchema.Body
	}

	return body
}
