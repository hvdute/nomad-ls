job "host-volume" {
  datacenters = ["dc1"]

  group "g" {
    volume "data" {
      type      = "host"
      source    = "data"
      read_only = false
    }

    task "t" {
      driver = "exec"
      config {
        command = "/bin/echo"
      }

      volume_mount {
        volume      = "data"
        destination = "local/data"
        read_only   = false
      }
    }
  }
}
