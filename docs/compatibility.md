# Compatibility

`nomad-ls` models one pinned Nomad release at a time. This page records which Nomad
specification each release targets, which differences are known, and which file kinds the
server understands.

## Pinned specification

The pin is defined once, in [`internal/nomad/version.go`](../internal/nomad/version.go):

| Field | Value |
| --- | --- |
| Version | 2.1.1 |
| Release date | 2026-10-29 |
| Tag | `v2.1.1` |
| Commit | `d0f21042997689c7690421ede8849be694e2ce46` |
| Source | <https://github.com/hashicorp/nomad> |
| Job-spec docs | <https://developer.hashicorp.com/nomad/docs/job-specification> |

The schemas are checked against a generated manifest of the Nomad `api` package
(`internal/schema/testdata/nomad_v2.1.1.json`). Regenerating the manifest from the pinned
checkout must produce a byte-identical file.

## Version matrix

| nomad-ls version | Nomad spec version | Nomad release date | Status |
| --- | --- | --- | --- |
| unreleased (`v0.1.0`) | 2.1.1 | 2026-10-29 | Current pin. Job-spec parity, static validation, the editor surface, workspace indexing, and every listed document kind. |
| `v0.0.8` | not pinned | — | Schema hand-maintained and unverified; no conformance or corpus test. |

The matrix is part of the release checklist (see [`releasing.md`](releasing.md)). A new Nomad
minor release is picked up by bumping the pin, not by tracking `main`.

## Document kinds

The server detects the document kind in three steps, and stops at the first match:

1. the LSP `languageId` sent in `didOpen`/`didChange`,
2. the file suffix,
3. the document content.

A generic identifier such as `hcl` or `plaintext` matches no language ID, so detection falls
through to the suffix and then to the content; `agent.hcl`, for example, is recognized as an
agent configuration from its root fields. A file that matches no step is reported as an
**unsupported file kind** and receives no schema, no job diagnostics, and no completion. There
is deliberately no fallback to the job schema.

| Document kind | `languageId` | Suffixes | Nomad command | Notes |
| --- | --- | --- | --- | --- |
| Job specification | `nomad-job` | `.nomad`, `.nomad.hcl` | `nomad job run`, `nomad job plan` | Only kind with `var.*`/`local.*` references, `dynamic` blocks, and driver-dependent `task.config` bodies. |
| Job variable file | `nomad-job-vars` | `.nomad.vars`, `.vars.hcl` | `nomad job run -var-file`, `nomad job plan -var-file` | Flat assignments without blocks. HCL only. |
| Nomad Variables | `nomad-variable` | `.nomad.var` | `nomad var put -f` | `path`, an optional `namespace`, and a required `items` block. This is the Nomad Variables API format, not a job `-var-file`. |
| Agent configuration | `nomad-agent` | `.nomad.agent` | `nomad agent -config` | Root attributes and blocks; no references or dynamic blocks. |
| ACL policy | `nomad-acl` | `.nomad.acl` | `nomad acl policy apply` | At least one policy block is required. |
| Namespace | `nomad-namespace` | `.nomad.ns` | `nomad namespace apply` | `name` is required. Covered by the conformance test. |
| Node pool | `nomad-node-pool` | `.nomad.np` | `nomad node pool apply` | One labeled `node_pool` block. |
| Resource quota | `nomad-resource-quota` | `.nomad.rq` | `nomad quota apply` | `name` and one `limit` block per region. |
| Volume | `nomad-volume` | `.nomad.csi`, `.nomad.dyn` | `nomad volume create`, `nomad volume register` | Body selected by `type`; create and register inferred from the file. |

`nomad-csi-volume` and `nomad-dynamic-host-volume` remain accepted as aliases for the
individual volume kinds; both infer create versus register exactly like `nomad-volume`.

The suffixes above are the ones the server detects. [`.zed/settings.json`](../.zed/settings.json)
maps the Zed file types; it maps no glob to the `nomad-job-vars` kind, so a job variable file is
detected by its suffix there. Other editors send whatever their configuration specifies; the
suffix and content steps keep those editors working when a client sends no useful language ID.

Volume specifications do not state whether they are used with `volume create` or
`volume register`, so the server infers the mode from the file: a CSI volume with `external_id`
is a registration, and a dynamic host volume with `host_path` is a registration. The inferred
mode controls only which attributes are required. Because the volume body depends on the
content, `nomad-volume` selects the CSI or host schema from `type` before that.

Common behavior and differences:

- **Same capabilities for every kind.** Completion, hover, signature help, formatting,
  navigation, and diagnostics are advertised once and work off whichever root schema is
  selected. There are no per-kind settings and no per-kind capabilities.
- **Only the job kind has references, dynamic blocks, and driver-dependent bodies.** The
  `var.*`/`local.*` scopes, `BodyExtensions{DynamicBlocks: true}`, and `DependentBody` driver
  configs are unique to the job schema. Agent, ACL, namespace, node pool, quota, volume, and
  variable files have none of those.
- **Formatting is HCL-only.** `hclwrite.Format` is applied to every kind. JSON files cannot be
  formatted, parsed, or validated.

### Unsupported file kinds

- JSON job specifications (`nomad job run -json`), including the `{"Job": ...}` wrapper form.
  `.json` and `.nomad.json` are deliberately not mapped to the job kind, so such a file is
  reported as an unsupported file kind.
- JSON job variable files. Only HCL is accepted for `-var-file`; JSON parsing was scoped out.

## Known gaps — job specification

The conformance test compares every job-spec body and the namespace spec with the manifest.
Each accepted difference is recorded in
[`internal/schema/testdata/known_gaps.json`](../internal/schema/testdata/known_gaps.json) with
a reason; the test fails when an entry becomes stale.

| Area | Difference | Why it is accepted |
| --- | --- | --- |
| `scaling.type` | Not modeled on `group.scaling` or `task.scaling`. | Undocumented; the valid values depend on the parent body (`horizontal` for groups, `vertical_cpu`/`vertical_mem` for tasks) and the shared schema is not split yet. |
| `network.reserved_ports` | Not modeled. | Missing schema; follow-up work. |
| `network.mbits`, `resources.disk`, `resources.iops`, `resources.network`, `logs.enabled`, `periodic.cron`, `template.vault_grace`, `vault.policies` | The schema marks the field deprecated, the `api` struct carries only a `COMPAT` comment, so the manifest cannot see the deprecation. | The deprecation comes from the Nomad documentation and is deliberate: users get a warning with the replacement. |
| `constraint` operator and shorthands | `operator` offers `is_set` and `is_not_set`, but the shorthand attribute forms are not modeled: `jobspec2` declares them in `constraintSpec` and never reads them, so a shorthand is reported as an unexpected attribute. The shorthands `distinct_hosts`, `distinct_property`, `regexp`, `semver`, `set_contains`, `set_contains_any`, and `version` are not fields of `api.Constraint` but stay in the schema. | `is_set`/`is_not_set` are not decodeable, so the shorthand is not offered; the other shorthands are kept so older files produce no false diagnostics. |
| `job.vault`, `job.secret`, `group.vault`, `group.secret` | Not fields of `api.Job`/`api.TaskGroup`. | `jobspec2` decodes them as top-level extras and propagates them to tasks; the manifest comparison cannot see them. |
| Job-level `task` blocks | Not a field of `api.Job`. | `jobspec2` wraps them in an implicit group. |
| `topology_request` on CSI and dynamic host volumes | The intermediate `topology` block is missing from the schema and the optional block is spelled `prefered` instead of `preferred`. | Not fixed; a valid `required { topology { segments { ... } } }` body is not accepted yet. |
| `secrets` on a dynamic host volume | The schema declares a `secrets` block, but `api.HostVolume` has no `Secrets` field. | Nomad ignores unknown root keys, so the block is harmless, but it is fictitious and should be removed. |

## Known gaps — other document kinds

These kinds are not covered by the conformance test; the list comes from a manual comparison
with Nomad v2.1.1 and from use.

- **Agent:** there is no agent-config conformance test. The manifest is generated from Nomad's
  `api` package only, not from `command/agent/config.go`, so the agent schema is verified by
  hand and by its corpus fixtures.
- **Volumes:** `mount_options` on a host volume is a real Nomad error ("host volumes cannot
  have mount options"). The dynamic host volume schema has no such block, so the file reports
  an unexpected block and the Nomad message is not reproduced. The `topology_request` and
  dynamic host `secrets` defects are listed in the table above.
- **Job variable files:** only HCL is accepted. A JSON `-var-file` is not parsed.
- **Not implemented:** JSON job specifications and `workspace/symbol`.

## Verification

Three tests protect the pin:

| Test | What it checks |
| --- | --- |
| `internal/schema/conformance` | Every job-spec body and the namespace spec against the manifest: presence, shape, type, deprecation, and labels. Stale allowlist entries fail. |
| `internal/schema/corpus_test.go` | Real jobs (authored and vendored from Nomad v2.1.1), invalid fixtures with expected diagnostics, and a no-false-positive set. Valid files must produce no `Unexpected attribute`, `Unexpected block`, or `Missing required attribute` diagnostic. |
| `internal/schema/job` per-body tests | One valid and one invalid snippet plus the expected completion candidates for every job-spec block. |

Per-kind and cross-kind corpus tests cover the agent, ACL, namespace, node pool, quota, volume,
variable, and job variable files.

CI runs `go vet`, `go build`, and `go test -race` on Linux, macOS, and Windows.

## Updating the pin

`CONTRIBUTING.md` documents the full workflow: sparse Nomad checkout, pin bump, manifest
regeneration, conformance run, allowlist updates, corpus refresh, and documentation updates.
In short:

```shell
$ go run ./tools/specgen -nomad-dir /tmp/nomad   # after bumping internal/nomad/version.go
$ go test ./internal/schema/conformance/...
$ go test ./internal/schema/...
```

Then update the tables in this file, `README.md`, and `FEATURES.md`, and add a
`CHANGELOG.md` entry.
