package schema_test

import (
	"testing"

	"github.com/loczek/nomad-ls/internal/languages"
)

func TestACLNamespacePolicy(t *testing.T) {
	requireCleanKind(t, languages.NomadACL, `
namespace "default" {
  policy = "read"
}
`)
}

func TestACLNamespaceCapabilities(t *testing.T) {
	requireCleanKind(t, languages.NomadACL, `
namespace "default" {
  capabilities = ["read-job", "list-jobs"]
}
`)
}

func TestACLNamespacePolicyAndCapabilities(t *testing.T) {
	requireCleanKind(t, languages.NomadACL, `
namespace "default" {
  policy       = "read"
  capabilities = ["submit-job"]
}
`)
}

func TestACLVariablesPath(t *testing.T) {
	requireCleanKind(t, languages.NomadACL, `
namespace "default" {
  capabilities = ["read-job"]

  variables {
    path "nomad/jobs/example/*" {
      capabilities = ["read", "list"]
    }
  }
}
`)
}

func TestACLVariablesPathRequiresLabel(t *testing.T) {
	requireKindError(t, languages.NomadACL, `
namespace "default" {
  variables {
    path {
      capabilities = ["read"]
    }
  }
}
`, "Not enough labels specified", `All "path" blocks must have 1 label(s)`)
}

func TestACLInvalidNamespaceCapability(t *testing.T) {
	requireKindError(t, languages.NomadACL, `
namespace "default" {
  capabilities = ["read-job", "frobnicate"]
}
`, "Invalid attribute value", `"frobnicate" is not one of`)
}

func TestACLOtherPolicyBlocks(t *testing.T) {
	src := `
node {
  policy = "read"
}

node_pool "batch" {
  policy = "write"
}

host_volume "data" {
  capabilities = ["mount-readonly"]
}

operator {
  capabilities = ["snapshot-save"]
}

sentinel {
  policy = "read"
}

quota {
  policy = "read"
}

plugin {
  policy = "list"
}
`

	requireCleanKind(t, languages.NomadACL, src)
}

func TestACLPolicyRequiredBlocks(t *testing.T) {
	// Nomad requires policy for these single-policy blocks.
	testCases := []struct {
		name string
		src  string
	}{
		{"agent", "agent {}\n"},
		{"node", "node {}\n"},
		{"quota", "quota {}\n"},
		{"plugin", "plugin {}\n"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			requireKindError(t, languages.NomadACL, tc.src,
				`Required attribute "policy" not specified`, `An attribute named "policy" is required here`)
		})
	}
}

func TestACLEmptyPolicy(t *testing.T) {
	requireKindError(t, languages.NomadACL, "", "Empty ACL policy", "at least one")
}

func TestACLCapabilitiesCompletion(t *testing.T) {
	candidates := completionAtKindCursor(t, languages.NomadACL, `
namespace "default" {
  capabilities = [__CURSOR__]
}
`)

	requireCompletion(t, candidates, "read-job", "list-jobs", "submit-job", "csi-read-volume")
}

func TestACLVariablesPathCapabilitiesCompletion(t *testing.T) {
	candidates := completionAtKindCursor(t, languages.NomadACL, `
namespace "default" {
  variables {
    path "nomad/jobs/example/*" {
      capabilities = [__CURSOR__]
    }
  }
}
`)

	requireCompletion(t, candidates, "read", "list", "write", "destroy", "deny")
}
