job "example" {
  group "example" {
    volume "data" {
      type   = "csi"
      source = "example"
    }

    task "example" {
      driver = "exec"
    }
  }
}
