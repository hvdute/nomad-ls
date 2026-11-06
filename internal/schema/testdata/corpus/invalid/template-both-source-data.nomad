job "example" {
  group "example" {
    task "example" {
      driver = "exec"

      config {
        command = "/bin/echo"
      }

      template {
        source      = "app.conf.tpl"
        data        = "key = value"
        destination = "local/app.conf"
      }
    }
  }
}
