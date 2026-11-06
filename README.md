<img src="banner.png" alt="Nomad Language Server">

A simple language server for [nomad](https://developer.hashicorp.com/nomad).

### Features

- Autocomplete
- Diagnostics
- Formatting
- Hover information
- Driver support (docker, exec, raw_exec, qemu, java)

### Compatibility

`nomad-ls` models the Nomad specification of one pinned Nomad release at a time. The
pin lives in [`internal/nomad/version.go`](internal/nomad/version.go) and the bundled
schema is checked against that release with a generated spec manifest.

| nomad-ls version | Nomad spec version | Nomad release date | Notes |
| ---------------- | ------------------ | ------------------ | ----- |
| unreleased       | 2.1.1              | 2026-10-29         | Current pin. |
| v0.0.8           | not pinned         |                    | Released before the specification was pinned. |

Regenerate the spec manifest from a Nomad checkout at the pinned tag:

```shell
$ go run ./tools/specgen -nomad-dir /path/to/nomad
```

### Building

```shell
$ make
```

### Editor Extensions

- [Zed](https://github.com/loczek/zed-nomad-extension)
- [VSCode](https://github.com/loczek/vscode-nomad-extension)

### Development setup with Zed

If you are already using the [Zed Nomad Extension](https://github.com/loczek/zed-nomad-extension) and want your changes in this repo to be reflected, please

1. Run `go install` in this repo to install the updated binary to your `$GOPATH`.
1. Open Zed's command palette (`Cmd+Shift+P`) and run `editor: restart language server`
