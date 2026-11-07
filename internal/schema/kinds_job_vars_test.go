package schema_test

import (
	"testing"

	"github.com/loczek/nomad-ls/internal/languages"
)

func TestJobVarsFlatAssignments(t *testing.T) {
	src := `
dc     = "dc1"
region = "global"

count   = 3
enabled = true
weight  = 0.5

tags = ["blue", "green"]
meta = {
  team = "platform"
}
`

	// The variable file schema must not require a job block or report the flat
	// assignments as unexpected attributes.
	requireCleanKind(t, languages.NomadJobVars, src)
}

func TestJobVarsRejectsBlocks(t *testing.T) {
	requireKindError(t, languages.NomadJobVars, `
dc = "dc1"

job "example" {}
`, "Unexpected block", `Blocks of type "job" are not expected here`)
}

func TestJobVarsAllowsExpressions(t *testing.T) {
	src := `
dcs      = concat(["dc1"], ["dc2"])
fallback = var.primary_dc
`

	requireCleanKind(t, languages.NomadJobVars, src)
}

func TestJobVarsIsNotDetectedForJobSpecs(t *testing.T) {
	job := []byte(`job "example" {}

dc = "dc1"
`)

	lang, ok := languages.DetectFromContent(job)
	if !ok {
		t.Fatal("DetectFromContent did not detect the job spec")
	}
	if lang != languages.NomadJob {
		t.Fatalf("DetectFromContent = %q, want %q", lang, languages.NomadJob)
	}
}

func TestJobVarsContentDetection(t *testing.T) {
	lang, ok := languages.DetectFromContent([]byte("dc = \"dc1\"\n"))
	if !ok {
		t.Fatal("DetectFromContent did not detect the variable file")
	}
	if lang != languages.NomadJobVars {
		t.Fatalf("DetectFromContent = %q, want %q", lang, languages.NomadJobVars)
	}
}
