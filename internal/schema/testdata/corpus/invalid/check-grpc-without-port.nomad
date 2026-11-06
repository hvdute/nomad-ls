job "example" {
  group "example" {
    service {
      name = "example"

      check {
        type     = "grpc"
        interval = "10s"
        timeout  = "2s"
      }
    }

    task "example" {
      driver = "exec"
    }
  }
}
