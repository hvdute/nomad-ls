<img src="banner.png" alt="Nomad Language Server">

A simple language server for [nomad](https://developer.hashicorp.com/nomad).

### Features

- Autocomplete for blocks, attributes, values, and references
- Diagnostics from the parser, the schema, and static validators
- Document formatting
- Hover information and signature help
- Driver support (docker, exec, raw_exec, qemu, java)
- Supported document kinds: job, agent, ACL, namespace, node pool, resource quota, CSI
  volume, dynamic host volume, and Nomad Variables

The full feature list, the supported LSP methods, and the limitations are in
[`FEATURES.md`](FEATURES.md).

### Compatibility

`nomad-ls` models the Nomad specification of one pinned Nomad release at a time. The pin lives
in [`internal/nomad/version.go`](internal/nomad/version.go) and the bundled schema is checked
against that release with a generated spec manifest.

| nomad-ls version | Nomad spec version | Nomad release date | Notes |
| ---------------- | ------------------ | ------------------ | ----- |
| unreleased       | 2.1.1              | 2026-10-29         | Current pin. |
| v0.0.8           | not pinned         |                    | Released before the specification was pinned. |

The [compatibility matrix](docs/compatibility.md) records the known gaps per document kind and
the file kinds the server understands.

To regenerate the spec manifest from a Nomad checkout at the pinned tag, and to update the pin
itself, follow the workflow in [`CONTRIBUTING.md`](CONTRIBUTING.md#updating-the-pinned-nomad-specification).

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

### Contributing

See [`CONTRIBUTING.md`](CONTRIBUTING.md). It documents the development setup, the test and
lint commands, the commit conventions, and the workflow for updating the pinned Nomad
specification.

### Changelog

See [`CHANGELOG.md`](CHANGELOG.md).

### License

`nomad-ls` is licensed under the Apache License, Version 2.0. See [`LICENSE`](LICENSE).

The job fixtures under `internal/schema/testdata/corpus/upstream/` are third-party material
and keep their own license (MPL-2.0). See [`NOTICE`](NOTICE) for the attribution.
