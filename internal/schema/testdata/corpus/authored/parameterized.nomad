job "dispatch" {
  datacenters = ["dc1"]
  type        = "batch"

  parameterized {
    payload       = "required"
    meta_required = ["id"]
    meta_optional = ["tag"]
  }

  group "run" {
    task "run" {
      driver = "raw_exec"
      config {
        command = "/bin/sh"
        args    = ["-c", "echo dispatch"]
      }
    }
  }
}
