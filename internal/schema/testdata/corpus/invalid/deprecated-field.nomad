job "example" {
  group "example" {
    task "example" {
      driver = "exec"

      resources {
        iops = 10
      }
    }
  }
}
