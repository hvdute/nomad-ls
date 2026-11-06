job "example" {
  type = "service"

  group "example" {
    max_run_duration = "1h"

    task "example" {
      driver = "exec"
    }
  }
}
