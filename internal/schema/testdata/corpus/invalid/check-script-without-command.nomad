job "example" {
  group "example" {
    service {
      name = "example"

      check {
        type     = "script"
        interval = "10s"
        timeout  = "2s"
      }
    }

    task "example" {
      driver = "exec"
    }
  }
}
