job "services" {
  datacenters = ["dc1"]

  group "g" {
    network {
      port "http" {
        to = 8080
      }
    }

    service {
      name         = "web"
      port         = "http"
      provider     = "consul"
      address_mode = "auto"
      tags         = ["web"]
      on_update    = "require_healthy"

      check {
        name           = "http"
        type           = "http"
        path           = "/health"
        interval       = "10s"
        timeout        = "2s"
        protocol       = "http"
        address_mode   = "alloc"
        initial_status = "passing"
        on_update      = "require_healthy"
      }

      check {
        name     = "tcp"
        type     = "tcp"
        port     = "http"
        interval = "10s"
        timeout  = "2s"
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
