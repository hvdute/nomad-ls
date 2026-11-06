job "spread" {
  datacenters = ["dc1"]

  constraint {
    attribute = "${attr.kernel.name}"
    value     = "linux"
  }

  constraint {
    distinct_hosts = true
  }

  constraint {
    regexp = "${attr.kernel.version}"
    value  = "^5\\."
  }

  affinity {
    attribute = "${node.datacenter}"
    value     = "dc1"
    weight    = 50
  }

  spread {
    attribute = "${node.datacenter}"
    weight    = 100

    target "dc1" {
      percent = 100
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
