job "example" {
  group "example" {
    volume "data" {
      type        = "host"
      source      = "example"
      access_mode = "single-node-writer"
    }

    task "example" {
      driver = "exec"
    }
  }
}
