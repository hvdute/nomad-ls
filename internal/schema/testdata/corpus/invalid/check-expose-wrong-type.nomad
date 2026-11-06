job "example" {
  group "example" {
    service {
      name = "example"
      port = "http"

      check {
        type     = "tcp"
        port     = "http"
        expose   = true
        name     = "example"
        interval = "10s"
        timeout  = "2s"
      }
    }

    task "example" {
      driver = "exec"
    }
  }
}
