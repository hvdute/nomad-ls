job "update" {
  datacenters = ["dc1"]

  update {
    max_parallel      = 2
    health_check      = "checks"
    min_healthy_time  = "10s"
    healthy_deadline  = "5m"
    progress_deadline = "10m"
    auto_revert       = true
    auto_promote      = true
    canary            = 1
    stagger           = "30s"
  }

  migrate {
    max_parallel = 1
    health_check = "checks"
  }

  group "g" {
    disconnect {
      lost_after          = "5m"
      replace             = true
      stop_on_client_after = "10m"
    }

    restart {
      attempts = 3
      delay    = "5s"
      interval = "1m"
      mode     = "fail"
    }

    reschedule {
      attempts       = 2
      interval       = "1h"
      delay          = "5s"
      delay_function = "exponential"
      max_delay      = "1m"
      unlimited      = false
    }

    task "t" {
      driver = "exec"
      config {
        command = "/bin/echo"
      }
    }
  }
}
