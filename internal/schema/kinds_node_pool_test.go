package schema_test

import (
	"testing"

	"github.com/loczek/nomad-ls/internal/languages"
)

func TestNodePoolSchedulerConfig(t *testing.T) {
	src := `
node_pool "batch" {
  description       = "Batch workloads"
  node_identity_ttl = "1h"

  meta {
    owner = "platform"
  }

  scheduler_config {
    scheduler_algorithm             = "binpack"
    memory_oversubscription_enabled = true
  }
}
`

	requireCleanKind(t, languages.NomadNodePool, src)
}

func TestNodePoolSchedulerAlgorithmEnum(t *testing.T) {
	src := `
node_pool "batch" {
  scheduler_config {
    scheduler_algorithm = "round-robin"
  }
}
`

	requireKindError(t, languages.NomadNodePool, src,
		"Invalid attribute value", `"round-robin" is not one of "binpack" or "spread"`)
}

func TestNodePoolBatchQueue(t *testing.T) {
	src := `
node_pool "batch" {
  batch_queue {
    constraint_timeout = "10m"

    fifo {}

    dynamic_priority {
      calc_interval = "15s"

      tenant_fairshare {
        tenant_type            = "metadata"
        metadata_key           = "tenant"
        cpu_weight             = 2
        memory_weight          = 1
        exclude_alloc_statuses = ["complete", "failed"]
      }

      age {
        weight = 3
        max    = "72h"
      }

      job_size {
        cpu_weight    = 5
        cpu_max       = 16000
        memory_weight = 1
        memory_max    = 65536
      }
    }
  }
}
`

	requireCleanKind(t, languages.NomadNodePool, src)
}

func TestNodePoolBatchQueueTenantTypeEnum(t *testing.T) {
	src := `
node_pool "batch" {
  batch_queue {
    dynamic_priority {
      tenant_fairshare {
        tenant_type   = "team"
        cpu_weight    = 1
        memory_weight = 1
      }
    }
  }
}
`

	requireKindError(t, languages.NomadNodePool, src,
		"Invalid attribute value", `"team" is not one of "namespace" or "metadata"`)
}

func TestNodePoolBatchQueueDoesNotRequireSchedulerConfig(t *testing.T) {
	// Nomad allows a node pool with only description and no scheduler_config
	// or batch_queue. Neither block may be reported as required.
	src := `
node_pool "default" {
  description = "Default pool"
}
`

	requireCleanKind(t, languages.NomadNodePool, src)
}

func TestNodePoolCompletion(t *testing.T) {
	candidates := completionAtKindCursor(t, languages.NomadNodePool, `
node_pool "batch" {
  __CURSOR__
}
`)

	requireCompletion(t, candidates, "batch_queue", "scheduler_config", "meta", "description")
}

func TestNodePoolBatchQueueCompletion(t *testing.T) {
	candidates := completionAtKindCursor(t, languages.NomadNodePool, `
node_pool "batch" {
  batch_queue {
    __CURSOR__
  }
}
`)

	requireCompletion(t, candidates, "fifo", "dynamic_priority", "constraint_timeout")
}
