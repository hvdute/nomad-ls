job "multi" {
  datacenters = ["dc1"]

  multiregion {
    strategy {
      max_parallel = 1
      on_failure   = "fail_local"
    }

    region "west" {
      count       = 1
      datacenters = ["dc1"]
    }
  }

  group "g" {
    task "t" {
      driver = "exec"
      config {
        command = "/bin/echo"
      }
    }
  }
}
