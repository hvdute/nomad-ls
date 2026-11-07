# Features

`nomad-ls` is a schema-driven language server for Nomad configuration files. It is offline:
it never contacts a Nomad agent, plugin, or cluster.

The `Nomad spec` column names the release whose specification the feature is checked against.
The pin is [`internal/nomad/version.go`](internal/nomad/version.go); see the
[compatibility matrix](docs/compatibility.md) for the release history and the known gaps.

| nomad-ls version | Nomad spec version | Nomad release date |
| --- | --- | --- |
| unreleased (`v0.1.0`) | 2.1.1 | 2026-10-29 |
| `v0.0.8` | not pinned | — |

## Schema and validation

| Feature | Status | Nomad spec |
| --- | --- | --- |
| Job-spec schema: attributes, blocks, labels, types | Supported | 2.1.1 |
| Spec manifest and conformance test | Supported for the job-spec bodies and the namespace spec | 2.1.1 |
| Corpus test (authored and vendored jobs, cross-kind files, invalid fixtures, no-false-positive set) | Supported | 2.1.1 |
| Attribute type validation (`datacenters = "dc1"` is an error) | Supported for literal values and expressions that resolve statically | 2.1.1 |
| Allowed-value (enum) validation | Supported | 2.1.1 |
| Cross-field rules (template `source`/`data`, volume modes, disconnect durations, `cpu`/`cores`, check requirements, duplicate labels, required `driver`) | Supported | 2.1.1 |
| Deprecation warnings with a replacement hint | Supported | 2.1.1 |
| Unknown-driver warning; third-party driver config is left unvalidated | Supported | 2.1.1 |
| Local `var.*`/`local.*` resolution within one file | Supported | 2.1.1 |
| Built-in references (`attr.*`, `meta.*`, `node.*`, `NOMAD_*`) | Supported, completion and hover | 2.1.1 |
| Agent, ACL, namespace, node pool, quota, volume, and variable schemas | Supported; per-kind and cross-kind corpus tests | 2.1.1 |
| Job variable files (`nomad job run -var-file`) | Supported by the `nomad-job-vars` kind: flat assignments, no blocks | 2.1.1 |
| JSON job specifications and JSON job variable files | Not supported | — |
| Cluster-aware validation (node attributes, plugin inventory, quota arithmetic) | Not supported by design | — |

## Language server capabilities

| LSP method | Status |
| --- | --- |
| `initialize`, `initialized` | Supported; reports the spec pin in the log |
| `shutdown`, `exit` | Supported |
| `textDocument/didOpen`, `didChange`, `didSave`, `didClose` | Supported; incremental sync |
| `textDocument/publishDiagnostics` | Supported; includes the document version and is cleared on close |
| `textDocument/completion`, `completionItem/resolve` | Supported for blocks, attributes, values, and references |
| `textDocument/hover` | Supported |
| `textDocument/signatureHelp` | Supported for functions |
| `textDocument/documentSymbol` | Supported; hierarchical when the client asks for it |
| `textDocument/foldingRange`, `selectionRange` | Supported |
| `textDocument/semanticTokens/full` | Supported when the client advertises semantic tokens |
| `textDocument/documentLink`, `codeLens` | Supported when the client advertises them; code lenses open the block documentation through `workspace/executeCommand` |
| `textDocument/definition`, `references` | Supported for `var.*` and `local.*` references |
| `textDocument/prepareRename`, `rename` | Supported for `var.*` and `local.*`; renames the declaration and every reference |
| `textDocument/codeAction` | Supported when the client supports code action literals: remove unexpected fields, add required attributes, replace deprecated fields, declare `var`/`local`, "did you mean" suggestions, and format document |
| Pull `textDocument/diagnostic` | Supported when the client advertises it and `diagnostics.mode` is not `push`; `unchanged` reports use the document version |
| `textDocument/formatting` | Supported; whole-document `hclwrite` formatting, HCL only |
| `textDocument/rangeFormatting`, `onTypeFormatting` | Supported; on-type triggers on `}` and newline |
| `textDocument/inlayHint` | Supported when the client advertises inlay hints and the setting is enabled |
| `workspace/didChangeConfiguration`, `didChangeWorkspaceFolders`, `didChangeWatchedFiles` | Supported |

Not supported: `workspace/symbol`, `textDocument/documentHighlight`,
`textDocument/linkedEditingRange`, `textDocument/moniker`, `textDocument/declaration`,
`textDocument/typeDefinition`, `textDocument/implementation`,
`textDocument/semanticTokens/range`, `textDocument/semanticTokens/full/delta`,
`codeAction/resolve`, `codeLens/resolve`, `documentLink/resolve`, `textDocument/willSave`,
`textDocument/willSaveWaitUntil`, `workspace/diagnostic`,
`workspace/didCreateFiles`, `workspace/didRenameFiles`, `workspace/didDeleteFiles`,
`callHierarchy/*`, `typeHierarchy/*`, `textDocument/inlineValue`, and `notebookDocument/*`.
The index refreshes from watched-file events instead of file-operation notifications, and
positions are always UTF-16.

Diagnostics are produced by the HCL parser, the schema, the reference check, and the
validators listed above. They are published on open and on save, and 200 ms after the last
change by default. The debounce is configurable. In pull mode the server answers
`textDocument/diagnostic` instead.

## Document kinds

| `languageId` | Nomad command | Nomad spec |
| --- | --- | --- |
| `nomad-job` | `nomad job run`, `nomad job plan` | 2.1.1 |
| `nomad-agent` | `nomad agent -config` | 2.1.1 |
| `nomad-acl` | `nomad acl policy apply` | 2.1.1 |
| `nomad-namespace` | `nomad namespace apply` | 2.1.1 |
| `nomad-node-pool` | `nomad node pool apply` | 2.1.1 |
| `nomad-resource-quota` | `nomad quota apply` | 2.1.1 |
| `nomad-volume` | `nomad volume create`, `nomad volume register` | 2.1.1 |
| `nomad-csi-volume` | Alias of `nomad-volume` for CSI volumes | 2.1.1 |
| `nomad-dynamic-host-volume` | Alias of `nomad-volume` for dynamic host volumes | 2.1.1 |
| `nomad-variable` | `nomad var put -f` (Nomad Variables format) | 2.1.1 |
| `nomad-job-vars` | `nomad job run -var-file` (flat assignment file) | 2.1.1 |

The server selects the kind in this order: the client `languageId`, the file suffix, and
finally the document content. A generic identifier such as `hcl` therefore falls back to the
suffix or the content; `agent.hcl`, for example, is recognized as an agent configuration. A
file that matches no supported kind is reported as unsupported and receives no job
diagnostics. The suffix table is in [`README.md`](README.md#supported-files).

`nomad-volume` selects the rest of the body from the `type` attribute (`csi` or `host`).
`nomad-csi-volume` and `nomad-dynamic-host-volume` remain available for editor
compatibility. The two variable formats are different documents: `nomad-variable` is the
Nomad Variables specification for `nomad var put -f` with a `path` and an `items` block,
while `nomad-job-vars` is the flat `-var-file` format.

## Workspace support

On `initialize`, `nomad-ls` indexes the workspace folders (`workspaceFolders`, or
`rootUri`/`rootPath` for older clients). It registers file watchers through
`client/registerCapability` and keeps the index current when a file is opened, edited, saved,
or closed.

Variable files (`*.vars.hcl` by default) declare input variables for job files in the same
workspace folder. A variable declared there is not reported as undeclared, and navigation to
the declaration uses the indexed variable targets. Configure the glob patterns with
`variableFiles`.

## Settings

Settings are read from `initializationOptions` and, when the client supports it, from the
`nomad-ls` section through `workspace/configuration`. `workspace/didChangeConfiguration`
re-reads them. A changed setting takes effect without a restart, except where noted. Invalid
values keep the default and are logged as warnings.

| Setting | Default | Description |
| --- | --- | --- |
| `diagnostics.mode` | `"auto"` | `"auto"` uses pull diagnostics when the client supports them. `"push"` always publishes. `"pull"` prefers pull when possible. The advertised pull capability is fixed at `initialize`. |
| `diagnostics.debounce` | `"200ms"` | Delay before a `didChange` validation. Accepts a duration string or a number of milliseconds. |
| `validation.schema` | `true` | Unexpected fields, missing required fields, block counts, block labels. |
| `validation.references` | `true` | Undeclared `var.` and `local.` references. |
| `validation.attributeTypes` | `true` | Attribute values whose type does not match the schema. |
| `validation.allowedValues` | `true` | Enum values outside the allowed set. |
| `validation.jobRules` | `true` | Cross-field job rules. |
| `validation.deprecated` | `true` | Deprecated fields. |
| `drivers.configStrictness` | `"strict"` | `"strict"` validates driver `config` blocks. `"loose"` suppresses diagnostics inside them. |
| `formatting.enabled` | `true` | Document, range, and on-type formatting. |
| `inlayHints.enabled` | client capability | Show inlay hints. |
| `variableFiles` | `["**/*.vars.hcl"]` | Glob patterns for variable files, relative to a workspace folder. |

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

## Benchmarks

Benchmarks cover open, change, completion, and hover on a job of about a thousand lines, plus
indexing and completion in a workspace with 100 files:

```shell
$ make bench
```

Completion has a p95 budget of 100 ms; the check is skipped under the race detector:

```shell
$ make bench-check
```

Validation results and decoder path contexts are cached per document revision, so a request
or validation that finds nothing changed does not walk the schema again.

## Known limitations

- The server is offline: it does not query a Nomad cluster, plugins, or node state, so
  constraints, quotas, and node attributes are not checked for feasibility.
- Only the built-in driver configurations are modeled. Any installed driver name is accepted;
  an unknown driver gets a warning and no `config` validation.
- JSON job specifications are not supported, including the `{"Job": ...}` wrapper form.
- Variable file values are not evaluated: a `var.` reference is treated as declared, not as a
  known constant.
- The first validation of a large job is the expensive operation, because the decoder copies
  the schema for every driver-dependent task block. Validation and path context results are
  cached per document revision.
- The advertised pull-diagnostics capability is fixed at `initialize`; changing
  `diagnostics.mode` changes how diagnostics are delivered but not the capability.
