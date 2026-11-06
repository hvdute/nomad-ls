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

### Supported files

`nomad-ls` detects the document kind in this order: the language identifier the client
sends, the file suffix, and then the document content. A generic identifier such as `hcl`
therefore falls back to the file name or the content; `agent.hcl`, for example, is
recognized as an agent configuration.

| Document kind        | Suffixes                                                   |
| -------------------- | ---------------------------------------------------------- |
| Job                  | `.nomad`, `.nomad.hcl`, `.nomad.json`, `.json`             |
| Agent configuration  | `.nomad.agent`                                             |
| ACL policy           | `.nomad.acl`                                               |
| Namespace            | `.nomad.ns`                                                |
| Node pool            | `.nomad.np`                                                |
| Resource quota       | `.nomad.rq`                                                |
| CSI volume           | `.nomad.csi`                                               |
| Dynamic host volume  | `.nomad.dyn`                                               |
| Variable file        | `.nomad.var`, `.nomad.vars`, `.vars.hcl`                   |

A file that matches no supported kind is reported as unsupported. It does not receive
job diagnostics.

### Workspace support

On `initialize`, `nomad-ls` indexes the workspace folders (`workspaceFolders`, or
`rootUri`/`rootPath` for older clients). It watches the indexed files through
`workspace/didChangeWatchedFiles` and keeps the index current when a file is opened,
edited, saved, or closed.

Variable files (`*.vars.hcl` by default) declare input variables for job files in the
same workspace folder. A variable declared there is not reported as undeclared, and
hovering a `var.` reference points at its declaration.

`*.vars.hcl` is the default; configure the glob patterns in `initializationOptions`:

```json
{
  "nomad-ls": {
    "variableFiles": ["**/*.vars.hcl", "**/*.tfvars"]
  }
}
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
