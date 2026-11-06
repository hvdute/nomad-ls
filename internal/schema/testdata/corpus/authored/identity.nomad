job "identity" {
  datacenters = ["dc1"]

  group "g" {
    task "t" {
      driver = "exec"
      config {
        command = "/bin/echo"
        args    = ["hi"]
      }

      identity {
        name        = "vault"
        aud         = ["vault.io"]
        file        = true
        filepath    = "local/vault.jwt"
        ttl         = "1h"
        change_mode = "restart"
      }
    }
  }
}
