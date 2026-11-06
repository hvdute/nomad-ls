job "example" {
  datacenters = ["dc1"]

  group "example" {
    network {
      port "http" {
        to = 8080
      }
    }

    service {
      name = "example"
      port = "http"

      check {
        type     = "http"
        path     = "/"
        interval = "10s"
        timeout  = "2s"
      }

      check {
        type     = "tcp"
        port     = "http"
        interval = "10s"
        timeout  = "2s"
      }

      check {
        type     = "grpc"
        port     = "http"
        interval = "10s"
        timeout  = "2s"
      }
    }

    task "example" {
      driver = "exec"

      config {
        command = "/bin/echo"
      }
    }
  }
}
