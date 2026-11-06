job "sysbatch" {
  datacenters = ["dc1"]
  type        = "sysbatch"
  priority    = 70
  all_at_once = true

  group "g" {
    task "t" {
      driver = "raw_exec"
      config {
        command = "/bin/echo"
        args    = ["sysbatch"]
      }
    }
  }
}
