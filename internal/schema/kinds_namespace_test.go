package schema_test

import (
	"testing"

	"github.com/loczek/nomad-ls/internal/languages"
)

const namespaceFixture = `
name        = "apps"
description = "Application workloads"
quota       = "production"

meta {
  owner   = "platform"
  contact = "platform@example.com"
}

capabilities {
  enabled_task_drivers    = ["docker", "exec"]
  disabled_task_drivers   = ["raw_exec"]
  enabled_network_modes   = ["bridge"]
  disabled_network_modes  = ["host"]
}

node_pool_config {
  default = "default"
  allowed = ["default", "batch-*"]
}

vault {
  default = "default"
  allowed = ["default", "apps-*"]
}

consul {
  default = "default"
  denied  = ["legacy-*"]
}
`

func TestNamespacePositive(t *testing.T) {
	requireCleanKind(t, languages.NomadNapespace, namespaceFixture)
}

func TestNamespaceMeta(t *testing.T) {
	requireKindError(t, languages.NomadNapespace, `
name = "apps"

meta {
  replicas = 3
}
`, "Incorrect attribute value type", `Incorrect value for attribute "replicas"`)
}

func TestNamespaceCapabilities(t *testing.T) {
	requireKindError(t, languages.NomadNapespace, `
name = "apps"

capabilities {
  enabled_task_drivers = "docker"
}
`, "Incorrect attribute value type", `Incorrect value for attribute "enabled_task_drivers"`)
}

func TestNamespaceNodePoolConfig(t *testing.T) {
	requireKindError(t, languages.NomadNapespace, `
name = "apps"

node_pool_config {
  default = ["default"]
}
`, "Incorrect attribute value type", `Incorrect value for attribute "default"`)
}

func TestNamespaceVault(t *testing.T) {
	requireKindError(t, languages.NomadNapespace, `
name = "apps"

vault {
  allowed = "default"
}
`, "Incorrect attribute value type", `Incorrect value for attribute "allowed"`)
}

func TestNamespaceConsul(t *testing.T) {
	requireKindError(t, languages.NomadNapespace, `
name = "apps"

consul {
  denied = "legacy-*"
}
`, "Incorrect attribute value type", `Incorrect value for attribute "denied"`)
}

func TestNamespaceUnknownAttribute(t *testing.T) {
	requireKindError(t, languages.NomadNapespace, `
name = "apps"

unknown = true
`, "Unexpected attribute", `An attribute named "unknown" is not expected here`)
}

func TestNamespaceMissingName(t *testing.T) {
	requireKindError(t, languages.NomadNapespace, `
description = "Application workloads"
`, `Required attribute "name" not specified`, `An attribute named "name" is required here`)
}

func TestNamespaceCompletion(t *testing.T) {
	candidates := completionAtKindCursor(t, languages.NomadNapespace, `
name = "apps"
__CURSOR__
`)

	requireCompletion(t, candidates,
		"description", "quota", "meta", "capabilities", "node_pool_config", "vault", "consul")
}
