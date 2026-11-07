job "example" {
  type = "service"

  group "example" {
    volume "data" {
      type        = "host"
      source      = "example"
      read_only   = false
      access_mode = "single-node-single-writer"
    }

    volume "logs" {
      type        = "host"
      source      = "example-logs"
      read_only   = true
      access_mode = "single-node-reader-only"
    }

    task "example" {
      driver = "exec"

      volume_mount {
        volume      = "data"
        destination = "/data"
      }

      volume_mount {
        volume      = "logs"
        destination = "/logs"
        read_only   = true
      }
    }
  }
}
