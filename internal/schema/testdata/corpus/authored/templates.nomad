job "templates" {
  datacenters = ["dc1"]

  group "app" {
    task "web" {
      driver = "docker"
      config {
        image = "nginx:1"
        ports = ["http"]
      }

      template {
        data        = "hello\n"
        destination = "local/hello.txt"
        change_mode = "noop"

        change_script {
          command       = "/bin/true"
          args          = []
          timeout       = "5s"
          fail_on_error = false
        }

        wait {
          min = "1s"
          max = "5s"
        }
      }

      template {
        source      = "local/file.tpl"
        destination = "local/file.txt"
        perms       = "0644"
        change_mode = "restart"
      }
    }

    network {
      port "http" {
        to = 80
      }
    }
  }
}
