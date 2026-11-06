job "docker" {
  datacenters = ["dc1"]

  group "g" {
    network {
      port "http" {
        to = 8080
      }
    }

    task "t" {
      driver = "docker"
      config {
        image             = "redis:7"
        args              = ["--port", "6379"]
        command           = "redis-server"
        entrypoint        = ["/bin/sh", "-c"]
        work_dir          = "/tmp"
        tty               = true
        interactive       = true
        privileged        = false
        readonly_rootfs   = false
        force_pull        = false
        volumes           = ["/tmp:/tmp"]
        network_mode      = "host"
        image_pull_timeout = "5m"
        labels            = [{ "app" = "demo" }]
      }

      resources {
        cpu    = 100
        memory = 64
      }
    }
  }
}
