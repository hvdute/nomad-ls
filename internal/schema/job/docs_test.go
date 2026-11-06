package job_test

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/hcl-lang/schema"
	"github.com/hashicorp/hcl/v2"
	"github.com/loczek/nomad-ls/internal/schema/job"
)

var placeholderDescriptions = []string{
	"ui docs",
	"secret docs",
	"scaling docs",
	"action docs",
	"identity docs",
}

func TestBlockDocsLinks(t *testing.T) {
	seen := make(map[string]struct{})
	var walk func(path string, body *schema.BodySchema)
	walk = func(path string, body *schema.BodySchema) {
		if body == nil {
			return
		}
		for name, block := range body.Blocks {
			key := path + "." + name
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}

			description := strings.TrimSpace(block.Description.Value)
			if description == "" {
				t.Errorf("%s: block has no description", key)
			}

			for _, placeholder := range placeholderDescriptions {
				if description == placeholder {
					t.Errorf("%s: block has placeholder description %q", key, placeholder)
				}
			}

			if block.Body != nil {
				if block.Body.DocsLink == nil || block.Body.DocsLink.URL == "" {
					t.Errorf("%s: block body has no docs link", key)
				}
			}

			walk(key, block.Body)
			for _, dependentBody := range block.DependentBody {
				walk(key, dependentBody)
			}
		}
	}

	walk("job", job.JobSchema)
}

func TestBlockDescriptionsAreNotPlaceholders(t *testing.T) {
	descriptions := map[string]string{
		"ui":       job.UISchema.Description.Value,
		"scaling":  job.ScalingSchema.Description.Value,
		"action":   job.ActionSchema.Description.Value,
		"identity": job.IdentitySchema.Description.Value,
	}

	for name, description := range descriptions {
		for _, placeholder := range placeholderDescriptions {
			if strings.TrimSpace(description) == placeholder {
				t.Errorf("%s: description is placeholder %q", name, placeholder)
			}
		}
	}
}

func TestBlockHover(t *testing.T) {
	src := `
job "example" {
  group "example" {
    task "example" {
      driver = "exec"

      config {
        command = "/bin/echo"
      }
    }
  }
}
`

	fixture := newJobFixture(t, src)

	offset := strings.Index(src, "group \"example\"")
	if offset < 0 {
		t.Fatal("fixture has no group block")
	}

	line, column := 1, 1
	for i := 0; i < offset; i++ {
		if src[i] == '\n' {
			line++
			column = 1
			continue
		}
		column++
	}

	hover, err := fixture.pathDec.HoverAtPos(context.Background(), testFileName, hcl.Pos{
		Line:   line,
		Column: column,
		Byte:   offset,
	})
	if err != nil {
		t.Fatal(err)
	}
	if hover == nil {
		t.Fatal("no hover data for group block")
	}

	if !strings.Contains(hover.Content.Value, "group") {
		t.Fatalf("hover does not describe the group block: %q", hover.Content.Value)
	}
	if !strings.Contains(hover.Content.Value, "job-specification/group") {
		t.Fatalf("hover does not link to the group docs: %q", hover.Content.Value)
	}
}
