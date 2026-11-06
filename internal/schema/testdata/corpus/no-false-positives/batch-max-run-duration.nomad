job "example" {
  type        = "batch"
  datacenters = ["dc1"]

  group "example" {
    max_run_duration = "1h"

    task "example" {
      driver = "exec"

      config {
        command = "/bin/echo"
      }
    }
  }
}
