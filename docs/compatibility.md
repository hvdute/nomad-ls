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
| unreleased (`v0.1.0`) | 2.1.1 | 2026-10-29 | Current pin. Job-spec parity, static validation, completion, hover, signature help, formatting, push diagnostics. |
| `v0.0.8` | not pinned | — | Schema hand-maintained and unverified; no conformance or corpus test. |

The matrix is part of the release checklist (see [`releasing.md`](releasing.md)). A new Nomad
minor release is picked up by bumping the pin, not by tracking `main`.

## Document kinds

The server selects the schema from the LSP `languageId` sent in `didOpen`/`didChange`. It does
not look at the file extension or the content. An unknown or missing `languageId` falls back to
`nomad-job` without a warning.

| `languageId` | Suffix in the Zed extension | Nomad command | Status |
| --- | --- | --- | --- |
| `nomad-job` | `**/*.nomad` | `nomad job run`, `nomad job plan` | Supported. Only kind with `var.*`/`local.*` references, `dynamic` blocks, and driver-dependent `task.config` bodies. |
| `nomad-agent` | `**/*.nomad.agent` | `nomad agent -config` | Supported with gaps (below). |
| `nomad-acl` | `**/*.nomad.acl` | `nomad acl policy apply` | Supported with gaps. |
| `nomad-namespace` | `**/*.nomad.ns` | `nomad namespace apply` | Supported. |
| `nomad-node-pool` | `**/*.nomad.np` | `nomad node pool apply` | Supported with gaps. |
| `nomad-resource-quota` | `**/*.nomad.rq` | `nomad quota apply` | Supported with gaps. |
| `nomad-csi-volume` | `**/*.nomad.csi` | `nomad volume create`, `nomad volume register` | Supported with gaps. |
| `nomad-dynamic-host-volume` | `**/*.nomad.dyn` | `nomad volume create`, `nomad volume register` | Supported with gaps. |
| `nomad-variable` | `**/*.nomad.var` | `nomad var put -f` | Supported with gaps. This is the Nomad Variables API format, not a job `-var-file`. |

The suffixes above match the Zed extension. Other editors send whatever their configuration
specifies; a `.hcl` file opened as plain `hcl` is treated as a job specification.

### Unsupported file kinds

- JSON job specifications (`nomad job run -json`), including the `{"Job": ...}` wrapper form.
- Job variable files passed to `nomad job run -var-file` or `-var-content`, in HCL or JSON.
- JSON forms of the ACL, namespace, node-pool, and quota specifications.

## Known gaps — job specification

The conformance test compares every job-spec body with the manifest. Each accepted difference
is recorded in [`internal/schema/testdata/known_gaps.json`](../internal/schema/testdata/known_gaps.json)
with a reason; the test fails when an entry becomes stale.

| Area | Difference | Why it is accepted |
| --- | --- | --- |
| `scaling.type` | Not modeled on `group.scaling` or `task.scaling`. | Undocumented; the valid values depend on the parent body (`horizontal` for groups, `vertical_cpu`/`vertical_mem` for tasks) and the shared schema is not split yet. |
| `network.reserved_ports` | Not modeled. | Missing schema; follow-up work. |
| `network.mbits`, `resources.disk`, `resources.iops`, `logs.enabled`, `periodic.cron`, `template.vault_grace`, `vault.policies` | The schema marks the field deprecated, the `api` struct carries only a `COMPAT` comment, so the manifest cannot see the deprecation. | The deprecation comes from the Nomad documentation and is deliberate: users get a warning with the replacement. |
| `constraint` legacy shorthands | Completion offers `distinct_hosts`, `distinct_property`, `regexp`, `semver`, `set_contains`, `set_contains_any`, and `version`, which `jobspec2` does not decode. | Kept so older files produce no false diagnostics. `is_set` and `is_not_set` are decoded and supported. |
| `job.vault`, `job.secret`, `group.vault`, `group.secret` | Not fields of `api.Job`/`api.TaskGroup`. | `jobspec2` decodes them as top-level extras and propagates them to tasks; the non-job document kinds note that they are job-spec only. |
| Job-level `task` blocks | Not a field of `api.Job`. | `jobspec2` wraps them in an implicit group. |

## Known gaps — other document kinds

These kinds are not yet covered by the conformance test; the list comes from a manual
comparison with Nomad v2.1.1.

- **Agent:** the root body is missing `http_disable_http2` and
  `http_disable_websocket_origin_check`; `client` is missing `network_speed`,
  `reservable_cores`, `client_min_port`, `client_max_port`,
  `bind_wildcard_default_host_network`, `nomad_service_discovery`, and `default_ineligible`;
  `server` is missing `protocol_version`, `plan_apply_pipeline`, and
  `deploy_query_rate_limit`; `telemetry` is missing `disable_rpc_rate_metrics_labels`.
- **Node pool:** the `scheduler_config` body still contains `description` and
  `node_identity_ttl` instead of `scheduler_algorithm` and
  `memory_oversubscription_enabled`, so real scheduler settings are reported as unexpected and
  invalid ones are suggested. The experimental `batch_queue` block is not modeled.
- **Resource quota:** `region_limit` is missing `secrets` and the `numa` block, the
  `node_pool` block has an empty body, `device` only models `count`, and the deprecated
  `variables_limit` is missing.
- **ACL:** `capabilities` is modeled as a single value rather than a list of capability
  strings, `policy` and `capabilities` are both required even though Nomad accepts either, and
  the `variables.path` block has no label.
- **CSI volume:** `external_id` (register-only) and `snapshot_id` (create-only) are both
  required, and `mount_options` is required although it is optional, so a `volume create` file
  reports false required-attribute errors. Create and register semantics are not
  distinguished.
- **Dynamic host volume:** `capability` is required although Nomad defaults it to
  `single-node-writer` and `file-system`; `plugin_id` and `node_id` are both optional although
  one of them is required depending on create versus register.
- **Nomad Variables:** `items` is optional in the schema, but Nomad requires it.

## Verification

Three tests protect the pin:

| Test | What it checks |
| --- | --- |
| `internal/schema/conformance` | Every job-spec body against the manifest: presence, shape, type, deprecation, and labels. Stale allowlist entries fail. |
| `internal/schema/corpus_test.go` | Real jobs (authored and vendored from Nomad v2.1.1), invalid fixtures with expected diagnostics, and a no-false-positive set. Valid files must produce no `Unexpected attribute`, `Unexpected block`, or `Missing required attribute` diagnostic. |
| `internal/schema/job` per-body tests | One valid and one invalid snippet plus the expected completion candidates for every job-spec block. |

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
