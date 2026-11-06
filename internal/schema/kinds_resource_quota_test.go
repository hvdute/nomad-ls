package schema_test

import (
	"testing"

	"github.com/hashicorp/hcl/v2"
	"github.com/loczek/nomad-ls/internal/languages"
)

func TestResourceQuotaRegionLimit(t *testing.T) {
	src := `
name        = "production"
description = "Production quota"

limit {
  region = "global"

  region_limit {
    cpu        = 2000
    cores      = 8
    memory     = 4096
    memory_max = 8192
    secrets    = 128

    numa {
      affinity = "require"
      devices  = ["nvidia/gpu"]
    }

    device "nvidia/gpu" {
      count = 2
    }

    storage {
      variables    = "10 GiB"
      host_volumes = "100 GiB"
    }

    node_pool "batch" {
      cpu        = 1000
      cores      = 4
      memory     = 2048
      memory_max = 4096
      secrets    = 64

      numa {
        affinity = "prefer"
      }

      device "nvidia/gpu" {
        count = 1
      }

      storage {
        variables    = "1 GiB"
        host_volumes = "10 GiB"
      }
    }
  }
}
`

	requireCleanKind(t, languages.NomadResourceQuota, src)
}

func TestResourceQuotaNumaAffinityEnum(t *testing.T) {
	src := `
name = "production"

limit {
  region = "global"

  region_limit {
    numa {
      affinity = "sometimes"
    }
  }
}
`

	requireKindError(t, languages.NomadResourceQuota, src,
		"Invalid attribute value", `"sometimes" is not one of "none", "prefer" or "require"`)
}

func TestResourceQuotaDeprecatedVariablesLimit(t *testing.T) {
	src := `
name = "production"

limit {
  region           = "global"
  variables_limit  = 1024

  region_limit {
    memory = 4096
  }
}
`

	requireDiagnostic(t, validateKindSource(t, languages.NomadResourceQuota, src), hcl.DiagWarning,
		`"variables_limit" is deprecated`, "region_limit.storage.variables")
}

func TestResourceQuotaNodePoolCompletion(t *testing.T) {
	candidates := completionAtKindCursor(t, languages.NomadResourceQuota, `
name = "production"

limit {
  region = "global"

  region_limit {
    node_pool "batch" {
      __CURSOR__
    }
  }
}
`)

	requireCompletion(t, candidates,
		"cpu", "cores", "memory", "memory_max", "secrets", "device", "numa", "storage")
}
