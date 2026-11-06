package job_test

import "testing"

func TestChangeScriptRunOnFirstRender(t *testing.T) {
	src := `
job "example" {
  group "example" {
    task "example" {
      driver = "docker"

      config {
        image = "redis:7"
      }

      template {
        destination = "local/example.conf"
        data        = "key = value"

        change_script {
          command              = "/bin/reload"
          args                 = ["--force"]
          timeout              = "10s"
          fail_on_error        = true
          run_on_first_render  = false
        }
      }
    }
  }
}
`

	requireNoDiagnostics(t, validateJobSource(t, src))
}
