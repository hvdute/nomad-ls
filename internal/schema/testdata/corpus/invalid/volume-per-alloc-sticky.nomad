job "example" {
  group "example" {
    volume "data" {
      type            = "csi"
      source          = "example"
      access_mode     = "single-node-writer"
      attachment_mode = "file-system"
      per_alloc       = true
      sticky          = true
    }

    task "example" {
      driver = "exec"
    }
  }
}
