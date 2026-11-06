job "lifecycle" {
  datacenters = ["dc1"]

  group "g" {
    task "setup" {
      driver = "exec"
      config {
        command = "/bin/sh"
        args    = ["-c", "true"]
      }

      lifecycle {
        hook    = "prestart"
        sidecar = false
      }

      action "ping" {
        command = "/bin/echo"
        args    = ["ping"]
      }
    }

    task "app" {
      driver = "exec"
      config {
        command = "/bin/echo"
        args    = ["app"]
      }

      lifecycle {
        hook = "poststart"
      }
    }
  }
}
