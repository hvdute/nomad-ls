job "artifact" {
  datacenters = ["dc1"]

  group "g" {
    task "t" {
      driver = "exec"
      config {
        command = "/bin/echo"
      }

      artifact {
        source      = "https://example.com/file.tar.gz"
        destination = "local/"
        mode        = "file"
        chown       = true
      }

      vault {
        policies    = ["read"]
        role        = "app"
        change_mode = "restart"
        env         = true
      }
    }
  }
}
