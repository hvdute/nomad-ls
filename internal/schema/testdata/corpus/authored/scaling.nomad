job "scaling" {
  datacenters = ["dc1"]

  group "g" {
    count = 2

    scaling {
      enabled = true
      min     = 1
      max     = 5
    }

    task "t" {
      driver = "exec"
      config {
        command = "/bin/echo"
      }
    }
  }
}
