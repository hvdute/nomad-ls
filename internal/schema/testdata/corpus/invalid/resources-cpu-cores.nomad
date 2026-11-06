job "example" {
  group "example" {
    task "example" {
      driver = "exec"

      resources {
        cpu    = 500
        cores  = 2
        memory = 256
      }
    }
  }
}
