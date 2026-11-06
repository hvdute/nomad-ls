job "periodic-report" {
  datacenters = ["dc1"]
  type        = "batch"

  periodic {
    cron             = "*/5 * * * *"
    prohibit_overlap = true
    time_zone        = "UTC"
  }

  group "report" {
    task "run" {
      driver = "exec"
      config {
        command = "/bin/echo"
        args    = ["report"]
      }
      resources {
        cpu    = 100
        memory = 32
      }
    }
  }
}
