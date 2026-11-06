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

## Known limitations

- The server is offline: it does not query a Nomad cluster, plugins, or node state.
- Only the built-in driver configurations are modeled.
- JSON job specifications and `-var-file` files are not supported yet.
