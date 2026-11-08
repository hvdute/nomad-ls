# Changelog

All notable changes to this project are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project
adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

`nomad-ls` models one pinned Nomad release at a time. Every section states the Nomad
specification version it applies to. The current pin is Nomad 2.1.1 (2026-10-29), recorded in
[`internal/nomad/version.go`](internal/nomad/version.go) and listed in the
[compatibility matrix](docs/compatibility.md).

## [0.5.0] - 2026-11-07

Nomad spec version: **2.1.1** (release date 2026-10-29, tag `v2.1.1`).

This release completes job-specification parity with the pinned Nomad release, adds static
validation on top of the schema, implements the editor surface and workspace support, brings
the other document kinds in line with the same release, and repairs the baseline defects.

### Added

- Reference-specification pin and tooling: `internal/nomad/version.go` holds the version,
  date, tag, commit, and source URLs, and the server logs the pin on `initialize`.
- `tools/specgen`, which extracts the `hcl:"..."` tags of the Nomad `api` package into a
  manifest that is checked in at `internal/schema/testdata/nomad_v2.1.1.json`.
- A conformance test that compares each job-spec body with the manifest and fails on a
  missing, extra, or mismatched attribute/block. Accepted differences need an entry in
  `internal/schema/testdata/known_gaps.json` with a reason and a task ID, and stale entries
  fail the test.
- A real-job corpus test: 18 authored fixtures, 17 demo jobs vendored from Nomad v2.1.1
  (MPL-2.0, see `NOTICE`), 28 invalid fixtures with expected diagnostics, and a
  no-false-positive set.
- A per-body test suite for the job schema: a valid snippet, an invalid snippet, and the
  expected completion candidates for every block.
- CI workflow that runs `go vet`, `go build`, and `go test -race` on Linux, macOS, and
  Windows for every push and pull request.
- Value completion for enumerated attributes: `job.type`, `network.mode`, `restart.mode`,
  `reschedule.delay_function`, `migrate.health_check`, `update.health_check`,
  `template.change_mode`, `vault.change_mode`, `identity.change_mode`, `artifact.mode`,
  `lifecycle.hook`, `csi_plugin.type`, `volume.type`/`access_mode`/`attachment_mode`,
  `constraint.operator`, `multiregion.strategy.on_failure`, `service.provider`/
  `address_mode`/`on_update`, `check.type`/`protocol`/`address_mode`/`initial_status`/
  `on_update`, the gateway TLS versions, and `envoy_dns_discovery_type`.
- Static validators: literal attribute types, enum values, cross-field job rules (template
  `source`/`data`, volume modes, disconnect durations, `cpu`/`cores`, check requirements,
  duplicate labels, required `driver`), deprecation warnings with replacement hints, and
  warnings for driver names outside the built-in set.
- Built-in reference targets and completion for `attr.*`, `meta.*`, `node.*`, and the
  documented `NOMAD_*` variables.
- Job-level `task` blocks, which Nomad wraps in an implicit group.
- `dynamic` blocks in every job body.
- `check.header` block and `check.advertise`/`notes` attributes.
- `group.max_run_duration`, with the deprecated `max_client_disconnect`,
  `stop_after_client_disconnect`, and `prevent_reschedule_on_lost` fields kept as warnings.
- `resources.disk`, `resources.iops`, and the deprecated `resources.network` block.
- `network.device`, `network.cidr`, and `network.ip` as documented API fields.
- `identity.extra_claims` and `identity.service_name`.
- `logs.enabled` (deprecated in favor of `disabled`) and `change_script.run_on_first_render`.
- Descriptions and documentation links for every job-spec block.
- The editor surface: document symbols (a tree when the client supports hierarchical symbols,
  a flat list otherwise), folding ranges for block bodies, multi-line expressions, and comment
  runs, selection ranges from the identifier up to the whole file, semantic tokens, document
  links, and documentation code lenses that open the block's documentation through
  `workspace/executeCommand`.
- Go-to-definition and find-references for `var.*` and `local.*`, plus `prepareRename` and
  `rename`, which rename the declaration and every reference.
- Code actions with stable diagnostic codes: remove an unexpected field, add a required
  attribute, replace a deprecated field, declare a missing `var`/`local`, "did you mean"
  suggestions for unknown attributes, and format document.
- Pull diagnostics: `textDocument/diagnostic` with `unchanged` reports keyed to the document
  version, and a diagnostic refresh when the result changes.
- Range formatting and on-type formatting, which triggers on `}` and a newline.
- Inlay hints for bodies that are missing required attributes.
- Incremental document synchronization with UTF-16 positions, and `completionItem/resolve` for
  documentation and additional text edits.
- File-kind detection from the client language ID, the file suffix, and the document content,
  in that order, with no fallback to the job schema.
- Workspace support: indexing of `workspaceFolders` (or `rootUri`/`rootPath` for older
  clients), `workspace/didChangeWorkspaceFolders`, `workspace/didChangeWatchedFiles` with a
  file-watcher registration, and a validation refresh when an indexed variable file changes.
- Job variable files as their own document kind (`nomad-job-vars`): `.vars.hcl` files declare
  the `var.*` inputs of the jobs in the same workspace folder, so a declared variable is not
  reported as undeclared and hovering the reference shows its declaration.
- A settings model, read from `initializationOptions` and, when the client supports it, from
  the `nomad-ls` section through `workspace/configuration`, and re-read on
  `workspace/didChangeConfiguration`. The settings and their defaults are
  `diagnostics.mode` (`"auto"`), `diagnostics.debounce` (`"200ms"`), `validation.schema`,
  `validation.references`, `validation.attributeTypes`, `validation.allowedValues`,
  `validation.jobRules`, `validation.deprecated` (all `true`), `drivers.configStrictness`
  (`"strict"`), `formatting.enabled` (`true`), `inlayHints.enabled` (follows the client
  capability), and `variableFiles` (`["**/*.vars.hcl"]`). An invalid value keeps its default
  and is logged as a warning.
- Benchmarks for open, change, completion, and hover on a job of about a thousand lines, plus
  workspace indexing, workspace completion, and repeated validation, with a completion latency
  budget (`make bench`, `make bench-check`).
- Node pool: `scheduler_config` now has `scheduler_algorithm` (`binpack`/`spread`) and
  `memory_oversubscription_enabled`, and the experimental `batch_queue` block is modeled.
- Resource quota: `region_limit` has `secrets` and the `numa` block, the `node_pool` body is
  filled in, and the deprecated `variables_limit` is offered.
- Agent: root `http_disable_http2` and `http_disable_websocket_origin_check`; `client`
  `network_speed`, `reservable_cores`, `client_min_port`, `client_max_port`,
  `bind_wildcard_default_host_network`, `nomad_service_discovery`, `default_ineligible`, and
  `log_file`; `server` `protocol_version`, `plan_apply_pipeline`, `deploy_query_rate_limit`,
  and `log_file`; `telemetry` `disable_rpc_rate_metrics_labels`.
- ACL: `capabilities` is a list of capability strings with value completion, `policy` and
  `capabilities` are both optional for the namespace, node pool, host volume, operator, and
  sentinel blocks, the `variables.path` block has its label, and a policy file without any
  policy block is reported.
- Volumes: one `nomad-volume` kind whose create or register semantics are inferred from the
  file (CSI: `external_id` means register; host: `host_path` means register). CSI
  `external_id` is required only for registration, `snapshot_id` is never required, and
  `mount_options` is optional. A dynamic host volume requires `plugin_id` for create and
  `node_id` with `host_path` for register; `capability` is optional and defaults the way Nomad
  does. CSI `parameters`, `secrets`, and `context` accept both the block and the object
  assignment form, and so does a dynamic host volume's `parameters`.
- Nomad Variables: `items` is required, as Nomad requires it.
- Per-kind and cross-kind corpus tests, so every document kind validates a clean file and
  reports the expected diagnostics.

### Changed

- `periodic.cron` is a string, and `periodic.crons` remains the list form.
- `scaling.min` and `scaling.max` are numbers.
- `multiregion.strategy.on_failure` is a string enum (`""`, `fail_all`, `fail_local`).
- `artifact.chown` is a boolean with a `false` default.
- `ui.link` is modeled as a block with `label` and `url` attributes.
- `volume.mount_options` is a block with `fs_type` and `mount_flags`.
- Map-typed fields are modeled as blocks: `artifact.options`/`headers`,
  `service.tagged_addresses`, `sidecar_service.meta`, `sidecar_task.config`/`env`/`meta`,
  `task.secret.env`, `proxy.config`, `upstream.config`, and `gateway.proxy.config`.
- `constraint.operator` accepts `set_contains_all`, `is_set`, and `is_not_set`.
- Document kinds are also selected from the file suffix and the content, so a client that
  sends a generic language ID no longer pins a file to the job schema. Unknown or unsupported
  files are reported as an unsupported file kind instead of receiving job diagnostics.
- The language ID list now includes `nomad-job-vars` for job variable files and `nomad-volume`
  for volume specifications; `nomad-csi-volume` and `nomad-dynamic-host-volume` remain as
  aliases.
- Diagnostics conversion now maps severity, keeps the detail text, survives a missing
  subject, and sets `isIncomplete` to the inverse of the decoder's `IsComplete`.
- `publishDiagnostics` carries the document version, `didChange` validation is debounced,
  diagnostics are cleared on `didClose`, and `didOpen` runs the same pipeline as `didChange`.
- The document store and document state are safe under concurrent requests; request handlers
  no longer panic on an unknown path.
- Restored the baseline test suite: the stale `internal/lsp` helpers are replaced with
  pipeline tests, and the position-conversion test computes the expected offset.

### Fixed

- The `resources` block offered `secret` instead of `secrets`, so a valid `secrets = 64`
  was reported as an unexpected attribute.
- `migrate.health_checks` reported a valid `health_check = "task_states"` as unexpected.
- `ui.description` and `network.hostname` no longer report a false deprecation warning.
- `network.ignore_collision` no longer shows the image-pull description.
- The duplicated and truncated `identity.filepath` and `identity.ttl` descriptions are
  rewritten.
- `job.vault_token` and `job.consul_token` are no longer offered, because Nomad 2.x rejects
  them on decode.
- `network.image_pull_timeout` is no longer offered as a network attribute; it is a Docker
  driver option and belongs under `task.config`.
- `vault.policies` and `template.vault_grace` show their deprecation with a replacement hint.
- A host volume with `access_mode` is accepted: Nomad validates host access modes itself, so
  only the CSI-only modes and the `read_only` requirement for `single-node-reader-only` are
  reported.
- Document symbols report every block that has no dedicated kind as `Struct`, so clients that
  render a default set of symbol kinds no longer hide the `job` block or a whole agent
  configuration.
- CSI volume `parameters`, `secrets`, and `context` accept the object assignment form as well
  as the block form, and so does a dynamic host volume's `parameters`, because Nomad decodes
  both forms.
- `.json` and `.nomad.json` no longer map to the job kind, so a JSON job specification is
  reported as an unsupported file kind instead of producing HCL parse errors.

### Removed

- `job.vault_token` and `job.consul_token`, removed in Nomad 2.x.
- `network.image_pull_timeout`, which was never a network-resource field.

## [0.0.8]

Nomad spec version: not pinned.

Last release before the specification was pinned. No changelog was kept for earlier releases;
`FEATURES.md` at that revision describes the behavior.
