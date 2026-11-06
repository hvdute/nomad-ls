job "cni" {
  datacenters = ["dc1"]

  group "g" {
    network {
      mode = "cni/mynet"

      dns {
        servers  = ["10.0.0.1"]
        searches = ["example.com"]
        options  = ["ndots:2"]
      }

      cni {
        args = {
          foo = "bar"
        }
      }

      port "http" {
        to           = 8080
        host_network = "public"
      }
    }

    task "t" {
      driver = "exec"
      config {
        command = "/bin/echo"
      }
    }
  }
}
