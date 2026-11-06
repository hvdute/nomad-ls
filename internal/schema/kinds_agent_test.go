package schema_test

import (
	"testing"

	"github.com/hashicorp/hcl/v2"
	"github.com/loczek/nomad-ls/internal/languages"
)

func TestAgentConfigurationParity(t *testing.T) {
	src := `
data_dir = "/opt/nomad/data"

http_disable_http2                   = true
http_disable_websocket_origin_check  = true

client {
  enabled                          = true
  network_speed                    = 1000
  reservable_cores                 = "1-3"
  client_min_port                  = 14000
  client_max_port                  = 14512
  bind_wildcard_default_host_network = false
  nomad_service_discovery          = false
  default_ineligible               = true
  log_file                         = "/var/log/nomad/client.log"

  server_join {
    retry_join     = ["10.0.0.1:4647"]
    retry_max      = 10
    retry_interval = "15s"
  }
}

server {
  enabled          = true
  bootstrap_expect = 1

  protocol_version          = 1
  plan_apply_pipeline       = 2
  deploy_query_rate_limit   = 50.5
  log_file                  = "/var/log/nomad/server.log"

  server_join {
    start_join = ["10.0.0.1:4647", "10.0.0.2:4647"]
  }
}

telemetry {
  disable_rpc_rate_metrics_labels = true
}
`

	diags := validateKindSource(t, languages.NomadAgent, src)
	// protocol_version is deprecated but still accepted.
	requireDiagnostic(t, diags, hcl.DiagWarning, `"protocol_version" is deprecated`, "has never been used")
}

func TestAgentServerJoinRetryFields(t *testing.T) {
	src := `
data_dir = "/opt/nomad/data"

server {
  enabled          = true
  bootstrap_expect = 1

  server_join {
    start_join     = ["10.0.0.1:4647"]
    retry_join     = ["10.0.0.2:4647"]
    retry_max      = 10
    retry_interval = "15s"
  }
}
`

	requireCleanKind(t, languages.NomadAgent, src)
}

func TestAgentTopLevelRetryFieldsRemoved(t *testing.T) {
	// Nomad 2.1 only accepts start_join and retry_* inside the server_join
	// block, not at the root of the server block.
	src := `
data_dir = "/opt/nomad/data"

server {
  enabled          = true
  bootstrap_expect = 1

  start_join = ["10.0.0.1:4647"]
}
`

	requireKindError(t, languages.NomadAgent, src,
		"Unexpected attribute", `An attribute named "start_join" is not expected here`)
}

func TestAgentClientCompletion(t *testing.T) {
	candidates := completionAtKindCursor(t, languages.NomadAgent, `
data_dir = "/opt/nomad/data"

client {
  __CURSOR__
}
`)

	requireCompletion(t, candidates,
		"network_speed",
		"reservable_cores",
		"client_min_port",
		"client_max_port",
		"bind_wildcard_default_host_network",
		"nomad_service_discovery",
		"default_ineligible",
		"log_file",
	)
}

func TestAgentRootCompletion(t *testing.T) {
	candidates := completionAtKindCursor(t, languages.NomadAgent, `
data_dir = "/opt/nomad/data"
__CURSOR__
`)

	requireCompletion(t, candidates,
		"http_disable_http2",
		"http_disable_websocket_origin_check",
	)
}

func TestAgentServerCompletion(t *testing.T) {
	candidates := completionAtKindCursor(t, languages.NomadAgent, `
data_dir = "/opt/nomad/data"

server {
  __CURSOR__
}
`)

	requireCompletion(t, candidates,
		"protocol_version",
		"plan_apply_pipeline",
		"deploy_query_rate_limit",
		"log_file",
	)
}
