job "drivers" {
  datacenters = ["dc1"]

  group "exec" {
    task "t" {
      driver = "exec"
      config {
        command = "/bin/echo"
        args    = ["exec"]
        work_dir = "/tmp"
      }
    }
  }

  group "raw_exec" {
    task "t" {
      driver = "raw_exec"
      config {
        command = "/bin/echo"
        args    = ["raw_exec"]
        work_dir = "/tmp"
      }
    }
  }

  group "java" {
    task "t" {
      driver = "java"
      config {
        jar_path    = "local/app.jar"
        class       = "com.example.App"
        class_path  = "local/lib"
        jvm_options = ["-Xmx128m"]
      }
    }
  }

  group "qemu" {
    task "t" {
      driver = "qemu"
      config {
        image_path  = "local/disk.qcow2"
        accelerator = "hvf"
        machine_type = "virt"
      }
    }
  }
}
