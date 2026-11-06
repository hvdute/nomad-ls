job "resources" {
  datacenters = ["dc1"]

  group "g" {
    task "t" {
      driver = "exec"
      config {
        command = "/bin/echo"
      }

      resources {
        cpu        = 500
        cores      = 2
        memory     = 256
        memory_max = 512
        secrets    = 64

        device "nvidia/gpu" {
          count = 1

          constraint {
            attribute = "${device.attr.memory}"
            operator  = ">="
            value     = "4 GiB"
          }
        }

        numa {
          affinity = "require"
        }
      }
    }
  }
}
