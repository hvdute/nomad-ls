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

      check {
        type     = "http"
        interval = "10s"
        timeout  = "2s"
      }
    }

    task "example" {
      driver = "exec"
    }
  }
}
