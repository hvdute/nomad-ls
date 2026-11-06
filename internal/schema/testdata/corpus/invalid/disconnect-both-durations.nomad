job "example" {
  group "example" {
    disconnect {
      lost_after           = "5m"
      stop_on_client_after = "10m"
    }

    task "example" {
      driver = "exec"
    }
  }
}
