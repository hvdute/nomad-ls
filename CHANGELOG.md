# Changelog

All notable changes to this project are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project
adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

`nomad-ls` models one pinned Nomad release at a time. Every section states the Nomad
specification version it applies to. The current pin is Nomad 2.1.1 (2026-10-29), recorded in
[`internal/nomad/version.go`](internal/nomad/version.go) and listed in the
[compatibility matrix](docs/compatibility.md).

## [Unreleased]

Nomad spec version: **2.1.1** (release date 2026-10-29, tag `v2.1.1`).

This release completes job-specification parity with the pinned Nomad release, adds static
validation on top of the schema, and repairs the baseline defects.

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

### Removed

- `job.vault_token` and `job.consul_token`, removed in Nomad 2.x.
- `network.image_pull_timeout`, which was never a network-resource field.

## [0.0.8]

Nomad spec version: not pinned.

Last release before the specification was pinned. No changelog was kept for earlier releases;
`FEATURES.md` at that revision describes the behavior.
