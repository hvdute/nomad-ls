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
| Nomad Variables      | `.nomad.var`                                               |
| Job variable file    | `.nomad.vars`, `.vars.hcl`                                 |

A file that matches no supported kind is reported as unsupported. It does not receive
job diagnostics.

The two variable formats are different documents. `.nomad.var` is a Nomad Variables
specification for `nomad var put -f`, with a `path` and an `items` block. `.nomad.vars`
and `.vars.hcl` are flat job variable files for `nomad job run -var-file`.

Volume specifications do not state whether they are used with `volume create` or
`volume register`. `nomad-ls` infers the mode: for CSI volumes, an `external_id` means
registration; for dynamic host volumes, a `host_path` means registration. The inferred
mode only controls which attributes are required. The `nomad-volume` language ID accepts
either volume kind and selects the rest of the body from `type`; `nomad-csi-volume` and
`nomad-dynamic-host-volume` remain available for editor compatibility.

### Workspace support

On `initialize`, `nomad-ls` indexes the workspace folders (`workspaceFolders`, or
`rootUri`/`rootPath` for older clients). It watches the indexed files through
`workspace/didChangeWatchedFiles` and keeps the index current when a file is opened,
edited, saved, or closed.

Variable files (`*.vars.hcl` by default) declare input variables for job files in the
same workspace folder. A variable declared there is not reported as undeclared, and
hovering a `var.` reference points at its declaration.

`*.vars.hcl` is the default; configure the glob patterns with `variableFiles` (see
[Settings](#settings)).

### Settings

Settings are read from `initializationOptions` and, when the client supports it, from
the `nomad-ls` section through `workspace/configuration`. `workspace/didChangeConfiguration`
re-reads them. A changed setting takes effect without a restart, except where noted.
Invalid values keep the default and are logged as warnings.

| Setting                        | Default           | Description |
| ------------------------------ | ----------------- | ----------- |
| `diagnostics.mode`             | `"auto"`          | `"auto"` uses pull diagnostics when the client supports them. `"push"` always publishes. `"pull"` prefers pull when possible. The advertised pull capability is fixed at `initialize`. |
| `diagnostics.debounce`         | `"200ms"`         | Delay before a `didChange` validation. Accepts a duration string or a number of milliseconds. |
| `validation.schema`            | `true`            | Unexpected fields, missing required fields, block counts, block labels. |
| `validation.references`        | `true`            | Undeclared `var.` and `local.` references. |
| `validation.attributeTypes`    | `true`            | Attribute values whose type does not match the schema. |
| `validation.allowedValues`     | `true`            | Enum values outside the allowed set. |
| `validation.jobRules`          | `true`            | Cross-field job rules. |
| `validation.deprecated`        | `true`            | Deprecated fields. |
| `drivers.configStrictness`     | `"strict"`        | `"strict"` validates driver `config` blocks. `"loose"` suppresses diagnostics inside them. |
| `formatting.enabled`           | `true`            | Document, range, and on-type formatting. |
| `inlayHints.enabled`           | client capability | Show inlay hints. |
| `variableFiles`                | `["**/*.vars.hcl"]` | Glob patterns for variable files, relative to a workspace folder. |

```json
{
  "nomad-ls": {
    "diagnostics": { "mode": "push", "debounce": "150ms" },
    "validation": { "deprecated": false },
    "drivers": { "configStrictness": "loose" },
    "variableFiles": ["**/*.vars.hcl", "**/*.tfvars"]
  }
}
```

### Performance

Benchmarks cover open, change, completion, and hover on a job of about a thousand
lines, plus indexing and completion in a workspace with 100 files:

```shell
$ make bench
```

Completion has a p95 budget of 100 ms; the check is skipped under the race detector:

```shell
$ make bench-check
```

Validation results and decoder path contexts are cached per document revision, so a
request or validation that finds nothing changed does not walk the schema again.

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
