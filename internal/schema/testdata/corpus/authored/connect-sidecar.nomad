job "connect" {
  datacenters = ["dc1"]

  group "g" {
    network {
      mode = "bridge"
      port "http" {
        to = 8080
      }
    }

    service {
      name = "api"
      port = "http"

      connect {
        sidecar_service {
          proxy {
            upstreams {
              destination_name      = "db"
              destination_namespace = "default"
              local_bind_port        = 5432
            }
          }
        }

        sidecar_task {
          name   = "sidecar"
          driver = "docker"
        }
      }
    }

    task "t" {
      driver = "exec"
      config {
        command = "/bin/echo"
      }
    }
  }
}
