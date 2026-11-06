job "example" {
  group "example" {
    task "example" {
      driver = "podman"

      config {
        image = "docker.io/library/redis:7"
      }
    }
  }
}
