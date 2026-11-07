job "example" {
  group "example" {
    volume "data" {
      type        = "host"
      source      = "example"
      access_mode = "multi-node-reader-only"
    }

    task "example" {
      driver = "exec"
    }
  }
}
