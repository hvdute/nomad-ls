<img src="banner.png" alt="Nomad Language Server">

A simple language server for [nomad](https://developer.hashicorp.com/nomad).

### Features

- Schema-driven completion for blocks, attributes, values, references, and driver configs
- Diagnostics from the parser, the schema, and static validators: attribute types, enum values,
  cross-field rules, and deprecated fields
- Hover, signature help, go-to-definition, find-references, rename, and quick fixes
- Document symbols, folding ranges, semantic tokens, document links, and documentation code lenses
- Document, range, and on-type formatting
- Workspace indexing with variable-file support, file watchers, and live settings
- Supported document kinds: job, agent, ACL, namespace, node pool, resource quota, CSI
  volume, dynamic host volume, Nomad Variables, and job variable files

The full feature list and the model limitations are in [`FEATURES.md`](FEATURES.md).

### Language server capabilities

Several capabilities are advertised only when the client declares support for them.

| Area | Methods | Notes |
| --- | --- | --- |
| Lifecycle | `initialize`, `initialized`, `shutdown`, `exit` | Reports the pinned Nomad spec in the log. |
| Synchronization | `textDocument/didOpen`, `didChange`, `didSave`, `didClose` | Incremental sync. |
| Diagnostics | `textDocument/publishDiagnostics`, `textDocument/diagnostic` | Push by default; pull when the client supports it and `diagnostics.mode` allows. |
| Completion | `textDocument/completion`, `completionItem/resolve` | Trigger characters: `=` `.` `"` `{` `(` `,`. |
| Hover and signatures | `textDocument/hover`, `textDocument/signatureHelp` | |
| Navigation | `textDocument/definition`, `textDocument/references`, `textDocument/documentSymbol`, `textDocument/foldingRange`, `textDocument/selectionRange` | Definition and references resolve `var.*` and `local.*`; document symbols are hierarchical when the client asks. |
| Edits | `textDocument/prepareRename`, `textDocument/rename`, `textDocument/codeAction` | Quick fixes: remove an unexpected field, add a required attribute, replace a deprecated field, declare a `var`/`local`, "did you mean" for unknown attributes, format document. |
| Presentation | `textDocument/semanticTokens/full`, `textDocument/documentLink`, `textDocument/codeLens`, `workspace/executeCommand`, `textDocument/inlayHint` | Code lenses open the block documentation; inlay hints show missing required attributes. |
| Formatting | `textDocument/formatting`, `textDocument/rangeFormatting`, `textDocument/onTypeFormatting` | HCL only. On-type formatting triggers on `}` and newline. |
| Workspace | workspace folders, `workspace/configuration`, `workspace/didChangeConfiguration`, `workspace/didChangeWorkspaceFolders`, `workspace/didChangeWatchedFiles` | Registers file watchers through `client/registerCapability`. |

### Not supported

- `workspace/symbol` — workspace-wide symbol search
- `textDocument/documentHighlight`, `textDocument/linkedEditingRange`, `textDocument/moniker`
- `textDocument/declaration`, `textDocument/typeDefinition`, `textDocument/implementation`
- `textDocument/semanticTokens/range` and `textDocument/semanticTokens/full/delta`
- `codeAction/resolve`, `codeLens/resolve`, `documentLink/resolve`
- `textDocument/willSave`, `textDocument/willSaveWaitUntil`
- `workspace/diagnostic` (workspace-wide pull)
- `workspace/didCreateFiles`, `workspace/didRenameFiles`, `workspace/didDeleteFiles`; the index
  refreshes from watched-file events instead
- `callHierarchy/*`, `typeHierarchy/*`, `textDocument/inlineValue`
- `notebookDocument/*`

Positions are always UTF-16, the LSP default. A client that advertises only `utf-8` or `utf-32`
is still answered in UTF-16 and the mismatch is logged. JSON job specifications are not
supported: a JSON file is reported as an unsupported file kind.

### Compatibility

`nomad-ls` models the Nomad specification of one pinned Nomad release at a time. The pin lives
in [`internal/nomad/version.go`](internal/nomad/version.go) and the bundled schema is checked
against that release with a generated spec manifest.

| nomad-ls version | Nomad spec version | Nomad release date | Notes |
| ---------------- | ------------------ | ------------------ | ----- |
| v0.5.0           | 2.1.1              | 2026-10-29         | Current pin. |
| v0.0.8           | not pinned         |                    | Released before the specification was pinned. |

The [compatibility matrix](docs/compatibility.md) records the known gaps per document kind and
the file kinds the server understands.

To regenerate the spec manifest from a Nomad checkout at the pinned tag, and to update the pin
itself, follow the workflow in [`CONTRIBUTING.md`](CONTRIBUTING.md#updating-the-pinned-nomad-specification).

### Supported files

`nomad-ls` detects the document kind in this order: the language identifier the client
sends, the file suffix, and then the document content. A generic identifier such as `hcl`
therefore falls back to the file name or the content; `agent.hcl`, for example, is
recognized as an agent configuration.

| Document kind        | Suffixes                                                   |
| -------------------- | ---------------------------------------------------------- |
| Job                  | `.nomad`, `.nomad.hcl`                                     |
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
hovering a `var.` reference shows its declaration.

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

### Editor Integration

#### Neovim

Neovim 0.11 and later need no plugin: `nomad-ls` is configured with `vim.lsp.config` and
enabled with `vim.lsp.enable`. Add `lsp/nomad_ls.lua` to your Neovim config directory:

```lua
---@type vim.lsp.Config
return {
  cmd = { 'nomad-ls', '--stdio' },
  filetypes = { 'hcl', 'nomad' },
  root_markers = { '.git' },
}
```

Then enable the server in your `init.lua`:

```lua
vim.lsp.enable('nomad_ls')
```

Neovim has no built-in filetype detection for Nomad files, so a `.nomad` file opens with an
empty filetype and no server attaches. Register the suffixes in `after/ftdetect/nomad.lua`:

```lua
vim.filetype.add {
  pattern = {
    ['.*%.nomad%.hcl']   = 'nomad',
    ['.*%.nomad%.acl']   = 'nomad',
    ['.*%.nomad%.agent'] = 'nomad',
    ['.*%.nomad%.csi']   = 'nomad',
    ['.*%.nomad%.dyn']   = 'nomad',
    ['.*%.nomad%.var']   = 'nomad',
    ['.*%.nomad%.vars']  = 'nomad',
    ['.*%.nomad%.ns']    = 'nomad',
    ['.*%.nomad%.np']    = 'nomad',
    ['.*%.nomad%.rq']    = 'nomad',
    ['.*%.vars%.hcl']    = 'nomad',
    ['.*%.nomad']        = 'nomad',
  },
}

-- Nomad files are HCL, so the hcl tree-sitter grammar highlights them.
vim.treesitter.language.register('hcl', 'nomad')
```

The patterns must not end in `$`: `vim.filetype.add` already anchors them, and a trailing
`$` silently matches nothing.

Because the server picks the document kind from the language identifier, then the suffix,
then the content, a file named `<name>.job.hcl` is detected by content sniffing only. While
the buffer is empty it has no schema, so completion returns nothing. Prefer the suffixes in
[Supported files](#supported-files) (`.nomad`, `.nomad.hcl`, `.nomad.<kind>`).

#### Zed

Install the [Zed Nomad Extension](https://github.com/loczek/zed-nomad-extension).

#### VS Code

Install the [VS Code Nomad
Extension](https://github.com/loczek/vscode-nomad-extension).

#### Other editors

Any client that can start a language server over stdio works:

```shell
$ nomad-ls --stdio
```

Use `--pipe <path>` for a unix socket or named pipe, and `--socket <port>` for TCP. Add
`--log-level debug` when reporting a problem.

### Trying a local build

Install the binary from this repository, then point your editor at it.

```shell
$ go install
```

`go install` writes `nomad-ls` to `$(go env GOPATH)/bin`. That directory must come before any
other `nomad-ls` on `PATH`; check with `which -a nomad-ls`.

**Zed.** Open the command palette (`Cmd+Shift+P`) and run
`editor: restart language server`.

**Neovim.** Restart Neovim, or restart just the client with
`:lua vim.lsp.enable('nomad_ls', false)` followed by `:lua vim.lsp.enable('nomad_ls')` and
re-opening the buffer. `:checkhealth vim.lsp` shows the attached clients and their versions. To
test a build without touching `PATH`, point `cmd` at the binary directly:

```lua
cmd = { '/absolute/path/to/nomad-ls', '--stdio' },
```

The server logs the build revision at startup; the Neovim LSP log
(`:lua vim.cmd.edit(vim.lsp.log.get_filename())`) or the Zed log shows it, and it should match
the commit you built.

### Contributing

See [`CONTRIBUTING.md`](CONTRIBUTING.md). It documents the development setup, the test and
lint commands, the commit conventions, and the workflow for updating the pinned Nomad
specification.

### Changelog

See [`CHANGELOG.md`](CHANGELOG.md).

### License

This repository grants no license. It carries no `LICENSE` file and no license terms, matching
the original project it derives from. All rights are reserved by the copyright holder: the code
may be viewed and forked on the hosting platform, but it may not be used, copied, modified, or
redistributed without permission.

The job fixtures under `internal/schema/testdata/corpus/upstream/` are third-party material,
licensed under MPL-2.0 by their authors. That license is unaffected by the absence of a license
on this repository. See [`NOTICE`](NOTICE) for the attribution.
