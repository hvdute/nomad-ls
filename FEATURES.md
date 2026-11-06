# Features

`nomad-ls` is a schema-driven language server for Nomad configuration files.

## Pinned specification

The schemas model the Nomad specification of the release pinned in
[`internal/nomad/version.go`](internal/nomad/version.go):

| nomad-ls version | Nomad spec version | Nomad release date |
| ---------------- | ------------------ | ------------------ |
| unreleased       | 2.1.1              | 2026-10-29         |
| v0.0.8           | not pinned         |                    |

## Language server features

- Autocomplete for blocks, attributes, values, and references
- Diagnostics from the HCL parser and the schema
- Document formatting
- Hover information
- Driver support (docker, exec, raw_exec, qemu, java)
- Supported document kinds: job, agent, ACL, namespace, node pool, resource quota,
  CSI volume, dynamic host volume, and Nomad Variables
- File-kind detection from the client language identifier, the file suffix, and the
  document content. See the file-suffix table in `README.md`.
- Files that match no supported kind are reported as unsupported instead of being
  validated against the job schema
- Workspace folders are indexed on initialize and kept current through file watchers
- Variable files (`*.vars.hcl`, configurable) declare `var.` references for job files
  in the same workspace folder
- Settings from `initializationOptions` and `workspace/configuration`, reloaded by
  `workspace/didChangeConfiguration`: diagnostics, validation toggles, driver config
  strictness, formatting, inlay hints, and variable file patterns
- Benchmarks for open, change, completion, and hover on a thousand-line job and for a
  workspace with 100 files (`make bench`); completion p95 budget check
  (`make bench-check`)

## Known limitations

- The server is offline: it does not query a Nomad cluster, plugins, or node state.
- Only the built-in driver configurations are modeled.
- JSON job specifications are parsed with the HCL parser and are not supported yet.
- Variable file values are not evaluated: a `var.` reference is treated as declared,
  not as a known constant.
- The advertised pull-diagnostics capability is fixed at `initialize`; changing
  `diagnostics.mode` changes how diagnostics are delivered but not the capability.
- The first validation of a large job is the expensive operation, because the decoder
  copies the schema for every driver-dependent task block. Completion and hover are
  much cheaper. Validation and path context results are cached per document revision.
