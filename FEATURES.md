# Features

`nomad-ls` is a schema-driven language server for Nomad configuration files. It is offline:
it never contacts a Nomad agent, plugin, or cluster.

The `Nomad spec` column names the release whose specification the feature is checked against.
The pin is [`internal/nomad/version.go`](internal/nomad/version.go); see the
[compatibility matrix](docs/compatibility.md) for per-release status and known gaps.

| nomad-ls version | Nomad spec version | Nomad release date |
| --- | --- | --- |
| unreleased (`v0.1.0`) | 2.1.1 | 2026-10-29 |
| `v0.0.8` | not pinned | — |

## Schema and validation

| Feature | Status | Nomad spec |
| --- | --- | --- |
| Job-spec schema: attributes, blocks, labels, types | Supported | 2.1.1 |
| Spec manifest and conformance test | Supported, job-spec bodies | 2.1.1 |
| Real-job corpus test (authored and vendored jobs) | Supported | 2.1.1 |
| Attribute type validation (`datacenters = "dc1"` is an error) | Supported for literal values and expressions that resolve statically | 2.1.1 |
| Allowed-value (enum) validation | Supported | 2.1.1 |
| Cross-field rules (template `source`/`data`, volume modes, disconnect durations, `cpu`/`cores`, check requirements, duplicate labels, required `driver`) | Supported | 2.1.1 |
| Deprecation warnings with a replacement hint | Supported | 2.1.1 |
| Unknown-driver warning; third-party driver config is left unvalidated | Supported | 2.1.1 |
| Local `var.*`/`local.*` resolution within one file | Supported | 2.1.1 |
| Built-in references (`attr.*`, `meta.*`, `node.*`, `NOMAD_*`) | Supported, completion and hover | 2.1.1 |
| Agent, ACL, namespace, node pool, quota, volume, and variable schemas | Supported with gaps, see the compatibility matrix | 2.1.1 |
| JSON job specifications and job `-var-file` files | Not supported | — |
| Cluster-aware validation (node attributes, plugin inventory, quota arithmetic) | Not supported by design | — |

## Language server capabilities

| LSP method | Status |
| --- | --- |
| `initialize` | Supported; reports the spec pin in the log |
| `shutdown` | Supported (no state to release) |
| `textDocument/didOpen`, `didChange`, `didSave`, `didClose` | Supported; full-text sync |
| `textDocument/publishDiagnostics` | Supported; includes the document version and is cleared on close |
| `textDocument/completion` | Supported for blocks, attributes, values, and references; `completionItem/resolve` is not implemented |
| `textDocument/hover` | Supported |
| `textDocument/signatureHelp` | Supported for functions |
| `textDocument/formatting` | Supported; whole-document `hclwrite` formatting, HCL only |
| `workspace/symbol`, `textDocument/documentSymbol` | Not supported |
| `textDocument/foldingRange`, `selectionRange`, `inlayHint` | Not supported |
| `textDocument/semanticTokens` | Not supported |
| `textDocument/documentLink`, `codeLens` | Not supported |
| `textDocument/definition`, `references`, `rename` | Not supported |
| `textDocument/codeAction`, pull `textDocument/diagnostic` | Not supported |
| `textDocument/rangeFormatting`, `onTypeFormatting` | Not supported |

Diagnostics are produced by the HCL parser, the schema, the reference check, and the
validators listed above. They are published on open, on save, and 200 ms after the last change
to a document.

## Document kinds

| `languageId` | Nomad spec |
| --- | --- |
| `nomad-job` | 2.1.1 |
| `nomad-agent` | 2.1.1 |
| `nomad-acl` | 2.1.1 |
| `nomad-namespace` | 2.1.1 |
| `nomad-node-pool` | 2.1.1 |
| `nomad-resource-quota` | 2.1.1 |
| `nomad-csi-volume` | 2.1.1 |
| `nomad-dynamic-host-volume` | 2.1.1 |
| `nomad-variable` (Nomad Variables API format) | 2.1.1 |

The suffix mapping and the gaps per kind are in the [compatibility matrix](docs/compatibility.md).

## Settings

There are no server settings yet. The server does not implement
`workspace/didChangeConfiguration`, so every limit is fixed in code: the `didChange` debounce is
200 ms and diagnostics are always on. Per-kind settings and a validation switch are not
available.

## Known limitations

- **Single-file scope.** References resolve against the open document only. A `var.*` declared
  in a variable file that the server cannot see is reported as undeclared.
- **Offline.** No cluster, plugin, or node state is consulted, so constraints, quotas, and
  node attributes are not checked for feasibility.
- **Built-in drivers only.** The `driver` attribute completes the five built-in drivers, but any
  installed driver name is accepted. Unknown drivers get a warning and no `config` validation.
- **Full sync only.** The server advertises `TextDocumentSyncKindFull` and does not apply
  incremental ranges.
- **Positions are code points.** LSP positions are interpreted as code points, not UTF-16 code
  units, so a line with astral-plane characters can shift the hover, completion, or diagnostic
  range.
- **Silent fallback.** An unknown or missing `languageId` is treated as a job specification, so
  a file opened with the wrong kind produces job diagnostics.
- **Unknown notifications return an error.** `initialized` and `exit` are not handled, and an
  unknown notification is answered with a JSON-RPC error instead of being ignored.
- **No edits beyond formatting.** Rename, quick fixes, and code actions are not implemented.
