package job_test

import (
	"testing"

	"github.com/hashicorp/hcl-lang/schema"
	"github.com/hashicorp/hcl/v2"
	"github.com/loczek/nomad-ls/internal/schema/job"
	"github.com/zclconf/go-cty/cty"
)

func TestSidecarProxyTypes(t *testing.T) {
	src := `
job "example" {
  group "example" {
    network {
      port "http" {
        to = 8080
      }
    }

    service {
      name = "example"
      port = "http"

      connect {
        sidecar_service {
          proxy {
            local_service_address = "127.0.0.1"
            local_service_port    = 8080

            transparent_proxy {
              exclude_inbound_ports = ["8080"]
              exclude_uids          = ["101", "102"]
            }
          }
        }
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

	requireNoDiagnostics(t, validateJobSource(t, src))
}

func TestSidecarProxyRejectsRemovedAttributes(t *testing.T) {
	for _, attr := range []string{"meta", "port"} {
		t.Run(attr, func(t *testing.T) {
			src := `
job "example" {
  group "example" {
    service {
      name = "example"

      connect {
        sidecar_service {
          proxy {
            ` + attr + ` = "value"
          }
        }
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
				"Unexpected attribute", `An attribute named "`+attr+`" is not expected here`)
		})
	}
}

func TestGatewayTLSAndSDS(t *testing.T) {
	src := `
job "example" {
  group "example" {
    network {
      port "http" {
        to = 8080
      }
    }

    service {
      name = "example"
      port = "http"

      connect {
        gateway {
          proxy {
            envoy_dns_discovery_type = "STRICT_DNS"
          }

          ingress {
            tls {
              enabled         = true
              tls_min_version = "TLSv1_2"
              tls_max_version = "TLSv1_3"
            }

            listener {
              port     = 8080
              protocol = "http"

              service {
                name = "example"

                tls {
                  sds {
                    cluster_name  = "sds-cluster"
                    cert_resource = "example-cert"
                  }
                }
              }
            }
          }
        }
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

	requireNoDiagnostics(t, validateJobSource(t, src))
}

func TestGatewayEnumCompletion(t *testing.T) {
	testCases := []struct {
		name   string
		parent []string
		field  string
		values []string
	}{
		{
			name:   "envoy_dns_discovery_type",
			parent: []string{"connect", "gateway", "proxy"},
			field:  "envoy_dns_discovery_type",
			values: []string{"STRICT_DNS", "LOGICAL_DNS"},
		},
		{
			name:   "tls_min_version",
			parent: []string{"connect", "gateway", "ingress", "tls"},
			field:  "tls_min_version",
			values: []string{"TLSv1_0", "TLSv1_1", "TLSv1_2", "TLSv1_3"},
		},
		{
			name:   "tls_max_version",
			parent: []string{"connect", "gateway", "ingress", "tls"},
			field:  "tls_max_version",
			values: []string{"TLSv1_0", "TLSv1_1", "TLSv1_2", "TLSv1_3"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			open := ""
			close := ""
			for _, block := range append([]string{"service"}, tc.parent...) {
				open += block + " {\n"
				close += "}\n"
			}

			src := `
job "example" {
  group "example" {
    ` + open + tc.field + ` = "__CURSOR__"
    ` + close + `
  }
}
`
			candidates := completionAtCursor(t, src)

			for _, value := range tc.values {
				requireCandidate(t, candidates, value)
			}
		})
	}
}

func TestConnectNativeIsBool(t *testing.T) {
	native := job.ConnectSchema.Attributes["native"]
	if native == nil {
		t.Fatal("connect.native is not modelled")
	}

	constraint, ok := native.Constraint.(schema.TypeAwareConstraint)
	if !ok {
		t.Fatal("connect.native constraint is not type aware")
	}

	typ, ok := constraint.ConstraintType()
	if !ok {
		t.Fatal("connect.native constraint has no type")
	}

	if !typ.Equals(cty.Bool) {
		t.Fatalf("connect.native type is %s, want bool", typ.FriendlyName())
	}
}
