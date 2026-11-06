variables {
  datacenters = ["dc1"]
  priority    = 50
  min         = 1
  max         = 3
  cpu         = 500
  template    = "key = value"
}

job "example" {
  datacenters = var.datacenters
  priority    = var.priority

  group "example" {
    scaling {
      min = var.min
      max = var.max
    }

    task "example" {
      driver = "exec"

      config {
        command = "/bin/echo"
      }

      resources {
        cpu = var.cpu
      }

      template {
        data        = var.template
        destination = "local/app.conf"
      }
    }
  }
}
