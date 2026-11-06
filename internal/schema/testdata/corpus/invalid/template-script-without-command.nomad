job "example" {
  group "example" {
    task "example" {
      driver = "exec"

      config {
        command = "/bin/echo"
      }

      template {
        source      = "app.conf.tpl"
        destination = "local/app.conf"
        change_mode = "script"

        change_script {
          timeout = "5s"
        }
      }
    }
  }
}
