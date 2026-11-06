job "group-without-task" {
  datacenters = ["dc1"]

  group "empty" {
    count = 1
  }
}
