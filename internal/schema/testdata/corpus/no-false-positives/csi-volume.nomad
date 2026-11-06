job "example" {
  datacenters = ["dc1"]

  group "example" {
    volume "data" {
      type            = "csi"
      source          = "example"
      access_mode     = "single-node-writer"
      attachment_mode = "file-system"
      per_alloc       = true
    }

    task "example" {
      driver = "exec"

      config {
        command = "/bin/echo"
      }
    }
  }
}
