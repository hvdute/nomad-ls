package schema_test

import (
	"testing"

	"github.com/loczek/nomad-ls/internal/languages"
)

func TestVariablePositive(t *testing.T) {
	requireCleanKind(t, languages.NomadVariable, `
path      = "nomad/jobs/example"
namespace = "default"

items {
  api_key = "secret"
  region  = "global"
}
`)
}

func TestVariableMissingItems(t *testing.T) {
	requireKindError(t, languages.NomadVariable, `
path      = "nomad/jobs/example"
namespace = "default"
`, `Too few blocks specified for "items"`, `At least 1 block(s) are expected for "items"`)
}

func TestVariableUnknownAttribute(t *testing.T) {
	requireKindError(t, languages.NomadVariable, `
path = "nomad/jobs/example"

items {
  key = "value"
}

dc = "dc1"
`, "Unexpected attribute", `An attribute named "dc" is not expected here`)
}

func TestVariableItemsCompletion(t *testing.T) {
	candidates := completionAtKindCursor(t, languages.NomadVariable, `
path = "nomad/jobs/example"
__CURSOR__
`)

	requireCompletion(t, candidates, "items", "namespace")
}
