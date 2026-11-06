package job_test

import "testing"

func TestMapTypedBlocks(t *testing.T) {
	src := `
job "example" {
  group "example" {
    volume "data" {
      type            = "csi"
      source          = "example-volume"
      access_mode     = "single-node-writer"
      attachment_mode = "file-system"

      mount_options {
        fs_type     = "ext4"
        mount_flags = ["ro", "noatime"]
      }
    }

    network {
      port "http" {
        to = 8080
      }
    }

    service {
      name = "example"
      port = "http"

      tagged_addresses {
        lan = "10.0.0.10"
      }
    }

    task "example" {
      driver = "docker"

      config {
        image = "redis:7"
      }

      artifact {
        source = "https://example.com/example.tar.gz"

        options {
          checksum = "sha256:0000"
        }

        headers {
          Authorization = "Bearer example"
        }
      }

      secret "database" {
        provider = "vault"
        path     = "secret/data/database"

        env {
          DATABASE_USER = "example"
        }
      }
    }
  }
}
`

	requireNoDiagnostics(t, validateJobSource(t, src))
}

func TestConnectMapTypedBlocks(t *testing.T) {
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
          meta {
            team = "platform"
          }

          proxy {
            config {
              envoy_log_level = "debug"
            }

            upstreams {
              destination_name      = "database"
              destination_namespace = "default"
              local_bind_port       = 5432

              config {
                connect_timeout_ms = 5000
              }
            }
          }
        }

        sidecar_task {
          config {
            image = "envoyproxy/envoy:v1.29"
          }

          env {
            ENVOY_LOG_LEVEL = "debug"
          }

          meta {
            owner = "platform"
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

func TestGatewayMapTypedBlocks(t *testing.T) {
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
            config {
              envoy_log_level = "debug"
            }

            envoy_gateway_bind_addresses "public" {
              address = "0.0.0.0"
              port    = 8080
            }
          }

          ingress {
            listener {
              port     = 8080
              protocol = "http"

              service {
                name = "example"

                request_headers {
                  add {
                    X-Forwarded-Host = "example.com"
                  }

                  set {
                    X-Frame-Options = "DENY"
                  }

                  remove = ["X-Internal"]
                }

                response_headers {
                  add {
                    X-Served-By = "example"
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

func TestEnvAndMetaDualForm(t *testing.T) {
	testCases := map[string]string{
		"job meta block": `
job "example" {
  meta {
    team = "platform"
  }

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
		"job meta object": `
job "example" {
  meta = {
    team = "platform"
  }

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
		"group meta object": `
job "example" {
  group "example" {
    meta = {
      team = "platform"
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
		"task env block": `
job "example" {
  group "example" {
    task "example" {
      driver = "docker"

      env {
        LOG_LEVEL = "debug"
      }

      config {
        image = "redis:7"
      }
    }
  }
}
`,
		"task env object": `
job "example" {
  group "example" {
    task "example" {
      driver = "docker"

      env = {
        LOG_LEVEL = "debug"
      }

      config {
        image = "redis:7"
      }
    }
  }
}
`,
		"task meta object": `
job "example" {
  group "example" {
    task "example" {
      driver = "docker"

      meta = {
        team = "platform"
      }

      config {
        image = "redis:7"
      }
    }
  }
}
`,
	}

	for name, src := range testCases {
		t.Run(name, func(t *testing.T) {
			requireNoDiagnostics(t, validateJobSource(t, src))
		})
	}
}
