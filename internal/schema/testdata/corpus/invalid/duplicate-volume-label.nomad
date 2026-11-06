job "example" {
  group "example" {
    volume "data" {
      type            = "csi"
      source          = "first"
      access_mode     = "single-node-writer"
      attachment_mode = "file-system"
    }

    volume "data" {
      type            = "csi"
      source          = "second"
      access_mode     = "single-node-writer"
      attachment_mode = "file-system"
    }

    task "example" {
      driver = "exec"
    }
  }
}
