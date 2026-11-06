# Plan: full Nomad job-specification support for `nomad-ls`

- **Status:** draft for review
- **Target specification:** Nomad **v2.1.1** (latest stable release, 2026-10-29)
- **Baseline:** `nomad-ls` at `aefde58` (`v0.0.8`), the revision described by `FEATURES.md`
- **Date:** 2026-11-07
- **Owner:** maintainer (single-person project; task sizes assume one Go developer familiar with `hcl-lang`)

---

## 1. Summary

`nomad-ls` is a schema-driven language server. Its job-spec schema is written by hand and has
drifted from the current Nomad specification. This plan:

1. Pins a reference Nomad version and adds a generated **spec manifest** plus a conformance test,
   so drift is detected instead of discovered by users.
2. Fixes every wrong or missing field in the job-spec schema, including block-vs-attribute shape,
   deprecations, and types.
3. Adds static validation that Nomad itself performs (types, enums, cross-field rules).
4. Then extends the editor surface (symbols, folding, semantic tokens, references, code actions,
   pull diagnostics, range formatting) and workspace support (multi-file variables, JSON jobspec).
5. Audits the non-job document kinds (agent, node pool, quota, ACL, volumes) against the same
   pinned Nomad release.

The minimum viable result for "full spec" is phases 0-2 plus the documentation task in phase 6.
Everything else is separate value and can ship independently.

---

## 2. What "full spec" means here

A job spec field is considered supported when all of the following hold:

- The field is present in the schema under the correct parent body.
- It has the correct HCL **shape**: attribute vs block, labels, repeatability.
- It has the correct **type** (string, number, bool, list, map, enum).
- Nomad's deprecation status is reproduced (`IsDeprecated` plus a replacement hint).
- Completion and hover expose it with a description and a documentation link.
- It does not produce a false `Unexpected attribute` / `Unexpected block` diagnostic.
- If the field is an enum, allowed values are offered by completion.

This plan does **not** attempt cluster-aware validation. `nomad-ls` stays offline: no calls to a
Nomad agent, no plugin inventory, no quota arithmetic, no constraint feasibility checks.

---

## 3. Verified baseline

- `FEATURES.md` accurately describes commit `aefde58` (`v0.0.8`).
- `go build ./...` succeeds with Go 1.27.3 (the module declares Go 1.26.2).
- The schema is hand-maintained in `internal/schema/**`; there is no generator, no manifest, and no
  spec-version constant.
- `go test ./...` does **not** pass at baseline:
  - `internal/lsp` tests fail to build: `CalculateByteOffset`, `CollectHoverInfo`,
    `CollectCompletions`, and `CollectDiagnostics` are undefined (the helpers were removed in an
    earlier refactor).
  - `TestConvertProtocolPosition` fails because its expected byte offset (182) is stale; the actual
    offset (169) is correct for the fixture at `internal/hcl2lsp/testdata/generic.nomad.hcl`.
  - There is no schema conformance test and no protocol test.
- `.github/workflows/build.yaml` only builds release archives on tags; `go test ./...` is commented
  out and no CI job runs tests, `go vet`, or the race detector.
- The LSP depends on the `loczek/hcl-lang` fork. The fork already exposes decoder APIs for document
  symbols, workspaces symbols, semantic tokens, document links, code lenses, and reference
  targets/origins. Those capabilities are currently unused.

How the comparison was done is documented in section 10.

---

## 4. Gap analysis

### 4.1 Confirmed schema bugs (these produce wrong behavior today)

| # | Location | Current schema | Nomad v2.1.1 | User-visible effect |
|---|---|---|---|---|
| 1 | `internal/schema/job/resources.go:55` | `secret` | `secrets` | A valid `secrets = 64` is reported as an unexpected attribute; completion offers an invalid name. |
| 2 | `internal/schema/job/migrate.go:22` | `health_checks` | `health_check` | A valid `health_check = "task_states"` is reported as unexpected. |
| 3 | `internal/schema/job/periodic.go:12` | `cron` of type list(string) | `cron` is a string; `crons` is the list | Wrong type, wrong default, bad completion. |
| 4 | `internal/schema/job/scaling.go:11,19` | `min`/`max` of type string | numbers | Wrong type and completion; blocks the type validator. |
| 5 | `internal/schema/job/multiregion.go:34` | `on_failure` of type bool | string enum (`fail_all`, `fail_local`, empty) | Wrong type and completion. |
| 6 | `internal/schema/job/artifact.go:67` | `chown` of type string, default `""` | bool, default `false` | Wrong type, wrong hover default. |
| 7 | `internal/schema/job/ui.go:18` | `ui.description` marked deprecated | Valid, documented | False deprecation warning and completion hint. |
| 8 | `internal/schema/job/network.go:46` | `network.hostname` marked deprecated | Valid, documented | False deprecation warning. |
| 9 | `internal/schema/job/network.go:48` | `network.image_pull_timeout` | Not a network field; it belongs in the Docker driver `config` | Completion offers an invalid field; valid Docker config still works but users are misled. |
| 10 | `internal/schema/job/volume.go` | `mount_options` is an attribute map | Block with `fs_type` (string) and `mount_flags` (list of strings) | A valid `mount_options { ... }` block is reported as unexpected. |
| 11 | `internal/schema/job/job.go:84,95` | `vault_token`, `consul_token` | Removed in Nomad 2.x | Completion offers fields that current Nomad rejects. |
| 12 | `internal/schema/node-pool/schema.go` | `scheduler_config` body contains `description` and `node_identity_ttl` | `scheduler_algorithm` (binpack/spread) and `memory_oversubscription_enabled` (bool) | Real scheduler-config fields are missing and invalid copies are suggested. |
| 13 | `internal/schema/job/ui.go` | `link` body is `AnyAttribute` | `label` and `url` strings | No completion; typos inside a `link` block are not caught. |
| 14 | `internal/schema/job/constraint.go` | `operator` enum lacks `set_contains_all`; shorthands `is_set`/`is_not_set` are missing | `jobspec2` accepts `set_contains_all`; `is_set`/`is_not_set` are declared in `constraintSpec`, but their decode semantics need verification | Incomplete value completion; some valid shorthand forms are missing or undocumented. |
| 15 | `internal/schema/job/identity.go` | `filepath` and `ttl` descriptions contain duplicated, truncated text | Clean single descriptions | Hover output is visibly broken. |

### 4.2 Missing job-spec fields

| Block | Missing field(s) | Nomad v2.1.1 source | Action |
|---|---|---|---|
| `group` | `max_run_duration` (duration, batch/sysbatch only) | `api/tasks.go` `TaskGroup.MaxRunDuration` | Add. |
| `group` | `max_client_disconnect`, `stop_after_client_disconnect`, `prevent_reschedule_on_lost` | Deprecated since 1.8, ignored since 1.10; use `disconnect` | Add as deprecated, with replacement hint. |
| `resources` | `disk` (number, deprecated), `iops` (number, deprecated), `network` block (deprecated) | `api/resources.go` | Add. |
| `network` | `device`, `cidr`, `ip` | `api/resources.go` `NetworkResource` (undocumented in current docs) | Verify with a parse probe, then add with an "undocumented" note. |
| `logs` | `enabled` (bool, deprecated in favor of `disabled`) | `api/tasks.go` `LogConfig` | Add as deprecated. |
| `change_script` | `run_on_first_render` (bool) | `api/tasks.go` `ChangeScript` | Add. |
| `identity` | `extra_claims` (list of strings) | `api/tasks.go` `WorkloadIdentity` | Add. |
| `identity` | `service_name` (string, undocumented) | `api/tasks.go` `WorkloadIdentity` | Verify with a parse probe, then add. |
| `check` | `header` block (`map[string][]string`), `advertise`, `notes` | `api/services.go` `ServiceCheck` | Add `header`; add `advertise`/`notes` after verification. |
| `job` | job-level `task` block (wrapped into an implicit group by `jobspec2`) | `jobspec2/types.config.go`, `decodeTopLevelExtras` | Add with `TaskSchema`; label is required. |
| `constraint` | shorthand attributes `is_set`, `is_not_set` | `jobspec2/hcl_conversions.go` `constraintSpec` | Add. |
| `scaling` | `type` (string) | `api/scaling.go` `ScalingPolicy.Type` | Add. |
| `service` | `check_restart` block (API field, not in current docs) | `api/services.go` `Service.CheckRestart` | Verify; add only if `jobspec2` accepts it. |
| `template` | none | — | Only description quality. |
| `vault` | none missing; `policies` should be marked deprecated | `api/tasks.go` `Vault` | Add `IsDeprecated`. |

### 4.3 Block-vs-attribute shape bugs

Nomad's `jobspec2` decodes map fields tagged `hcl:",block"` from HCL blocks. Several of those are
modeled in `nomad-ls` as attributes, so valid configuration is reported as an unexpected block.

| Block | Field | Current | Correct |
|---|---|---|---|
| `artifact` | `options`, `headers` | attribute map | block with arbitrary string attributes |
| `service` | `tagged_addresses` | attribute map | block with arbitrary string attributes |
| `connect.sidecar_service` | `meta` | attribute map | block |
| `connect.sidecar_task` | `config`, `env`, `meta` | attribute maps | blocks |
| `task.secret` | `env` | attribute map | block |
| `connect.sidecar_service.proxy` | `config` | attribute map | block |
| `connect.sidecar_service.proxy.upstreams` | `config` | attribute map | block |
| `connect.gateway.proxy` | `config` | attribute map | block |
| `group.volume` | `mount_options` | attribute map | block with `fs_type` and `mount_flags` |
| `service.check` | `header` | missing | block |

Two fields are deliberately dual-form in Nomad: `job`/`group`/`task` `env` and `meta` can be written
as a block or assigned as an object (`jobspec2` has `decodeAsAttribute` for those). The schema
currently models only the block form. Decide whether to support both forms or document the
limitation (see risks).

### 4.4 Schema quality (not all are bugs, all hurt usability)

- **Enums are modeled as plain strings.** This loses value completion for at least:
  `job.type`, `network.mode`, `service.address_mode`, `service.on_update`, `check.type`,
  `check.protocol`, `check.address_mode`, `check.initial_status`, `check.on_update`,
  `restart.mode`, `reschedule.delay_function`, `migrate.health_check`,
  `update.health_check`, `template.change_mode`, `vault.change_mode`,
  `identity.change_mode`, `artifact.mode`, `lifecycle.hook`, `csi_plugin.type`,
  `volume.access_mode`, `volume.attachment_mode`, `gateway` TLS fields and
  `envoy_dns_discovery_type`, and most Docker driver enums.
- **Placeholder descriptions remain.** Examples: `ui docs`, `secret docs`, `scaling docs`,
  `action docs`, `network.mode` is empty, `multiregion` region has no description.
- **No documentation links** on many blocks; the ones that exist are inconsistent.
- **Defaults are sometimes wrong or fabricated** (for example `artifact.chown`).
- **No `DocsLink` or `HoverURL` metadata**, even though `hcl-lang` supports both.
- **No consistent Enterprise markers** (`schemautils.EnterpriseOnly` is used only in some places).

### 4.5 Driver coverage

The five built-in drivers (`docker`, `exec`, `raw_exec`, `java`, `qemu`) appear to cover the current
Nomad documentation options; no obvious task-config gap was found in the docs review. A
manifest-based check is still recommended before calling them complete. This is **not** a priority.

Remaining driver questions:

- The `driver` attribute only offers five values, but Nomad accepts any installed driver plugin.
  Unknown drivers correctly receive no config diagnostics, so this is a completion gap, not a
  correctness bug.
- Third-party drivers (`podman`, `containerd`, etc.) have no config schema. This is out of scope for
  "core Nomad spec", but should be documented.

### 4.6 LSP protocol gaps

`FEATURES.md` lists most of these. `hcl-lang` support is noted because it determines effort.

| Capability | Today | hcl-lang support | Task |
|---|---|---|---|
| `initialized` | Returns "unimplementhed method" error | trivial | LSP-01 |
| `exit`, `shutdown` | `shutdown` is a no-op, `exit` unhandled | trivial | LSP-01 |
| Unknown notifications | Return JSON-RPC errors | trivial | LSP-01 |
| Completion triggers | None (`CompletionOptions{}`) | supported | LSP-02 |
| Completion `IsIncomplete` | Inverted (`cands.IsComplete`) | — | FND-06 |
| Completion resolve | Not implemented | `ResolveCandidate` | LSP-02 |
| Document symbols | Not implemented | `SymbolsInFile` | LSP-03 |
| Folding ranges | Not implemented | manual | LSP-04 |
| Semantic tokens | Not implemented | `SemanticTokensInFile` | LSP-05 |
| Document links | Not implemented | `LinksInFile` | LSP-06 |
| Code lens | Not implemented | `CodeLensesForFile` | LSP-06 |
| Definition / references | Not implemented | reference target/origin APIs | LSP-07 |
| Rename / prepare rename | Not implemented | manual over reference APIs | LSP-08 |
| Code actions / quick fixes | Not implemented | manual | LSP-09 |
| Pull diagnostics | Push only | manual | LSP-10 |
| Range / on-type formatting | Whole document only | manual | LSP-11 |
| Workspace symbols | Not implemented | `Symbols` | LSP-13 / WS-02 |
| Inlay hints, selection range | Not implemented | manual | LSP-12 (optional) |
| JSON jobspec | Not implemented | `hcl/v2/json` + fork tests | WS-04/05 |
| Incremental sync | Full sync only | manual | LSP-01 |
| Position encoding | Counts runes, not UTF-16 | manual | LSP-01 |
| Workspace folders / settings | Not implemented | manual | WS-02/03 |
| `didSave` / watched files | Not implemented | manual | LSP-01 / WS-02 |

### 4.7 Runtime correctness and robustness

These are small but affect every request and should be fixed before new features:

- `HandleTextDocumentHover`, `HandleTextDocumentCompletion`, `HandleTextDocumentSignatureHelp`
  call `panic(err)` when `decoder.Path` fails. A stale or unsupported URI crashes the goroutine.
- `hcl2lsp.Diagnostics` drops `Severity` and `Detail`, and dereferences `v.Subject` without a nil
  check. Diagnostics without a subject panic.
- `hcl2lsp.Completions` assumes `v.TextEdit` is non-nil and always advertises snippet insertion.
- `CompletionList.IsIncomplete` is set to `cands.IsComplete` (inverted).
- `Store.files` is a plain map mutated and read from per-request goroutines without a mutex.
- `Document.Version` is never set on `didChange`, and `FileNameVersioned` ignores the version.
- `hcl2lsp.Position` counts runes, while LSP positions default to UTF-16 code units.
- `getLastPostionFromBytes` counts runes too.
- Request parameters are logged at info level on every hover/completion/signature call.
- `didOpen` runs schema validation but not the undefined `var.*`/`local.*` check that `didChange`
  runs, so diagnostics change after the first edit.
- Diagnostics are not cleared on `didClose`.

### 4.8 Non-job document kinds

| Kind | Finding |
|---|---|
| Node pool | `scheduler_config` body is copy-pasted from the parent block (see bug #12). The new experimental `batch_queue` block from Nomad 2.1 is missing entirely. |
| Resource quota | `region_limit` is missing `secrets` and the `numa` block; `node_pool` has an empty body; `device` only models `count`; deprecated `variables_limit` is missing. |
| Agent | Root is missing `http_disable_http2` and `http_disable_websocket_origin_check`. `client` is missing `network_speed`, `reservable_cores`, `client_min_port`, `client_max_port`, `bind_wildcard_default_host_network`, `nomad_service_discovery`, `default_ineligible`, and `log_file`. `server` is missing `protocol_version`, `plan_apply_pipeline`, `deploy_query_rate_limit`, and `log_file`. `telemetry` is missing `disable_rpc_rate_metrics_labels`. |
| Namespace | Matches the API shape; needs a conformance test rather than changes. |
| ACL | Every capability *value* exists, but `capabilities` is modeled as a single value instead of a list; `policy` and `capabilities` are both marked required even though Nomad accepts either; the `variables.path` block has no label. |
| CSI and dynamic host volumes | Create vs register semantics are not represented; the CSI schema marks register-only `external_id` and create-only `snapshot_id` as required (and `mount_options`, which is optional); the host-volume schema marks `capability` as required even though Nomad defaults it. |
| Variable file kinds | `items` is documented as required but the schema leaves it optional; `nomad-variable` is the Nomad Variables API spec, not a job `-var-file`. |

### 4.9 File kinds and per-kind differences

The server chooses the schema **only** from the LSP `languageId` supplied in `didOpen`/`didChange`
(`internal/languages/const.go`). It does not inspect the file extension or the content. An unknown
or missing `languageId` falls back to `nomad-job` (`languages.NewFromString`). All kinds share the
same HCL parser, validator pipeline, completion/hover/signature code, and `hclwrite` formatting;
only the root body schema differs.

| `languageId` | Intended file | Suffix used by `.zed/settings.json` | Root schema | Kind-specific behavior / gaps |
|---|---|---|---|---|
| `nomad-job` | Job spec HCL; also the fallback for unknown IDs | `**/*.nomad` | `job.RootSchema` | Only kind with `var.*`/`local.*` references, `dynamic` blocks, `variables`/`locals`, and driver-dependent `task.config` bodies. JSON jobs unsupported. `.nomad.hcl` is not in the Zed setting. |
| `nomad-agent` | Agent configuration | `**/*.nomad.agent` | `agent.RootSchema` | Top-level attributes/blocks; no references or dynamic blocks. `data_dir` is required. Missing fields listed in 4.8. |
| `nomad-acl` | ACL policy file | `**/*.nomad.acl` | `acl.RootSchema` | Policy blocks (`namespace`, `node`, `node_pool`, `host_volume`, `operator`, `quota`, `plugin`, `sentinel`, `agent`). `capabilities` is a list in Nomad but a single value here; `policy`+`capabilities` are both required; `variables.path` label missing. |
| `nomad-namespace` | Namespace spec | `**/*.nomad.ns` | `namespace.RootSchema` | `name` required; blocks for metadata, capabilities, node pool, Vault, Consul. |
| `nomad-node-pool` | Node pool spec | `**/*.nomad.np` | `nodePool.RootSchema` | One labeled `node_pool` block; `scheduler_config` wrong; `batch_queue` missing. |
| `nomad-resource-quota` | Resource quota spec | `**/*.nomad.rq` | `resourceQuota.RootSchema` | `name` required, `limit`/`region_limit`; missing `secrets`/`numa`; `node_pool` body empty. |
| `nomad-csi-volume` | CSI volume spec | `**/*.nomad.csi` | `csi.RootSchema` | `type = "csi"` is fixed; register-only `external_id` and create-only `snapshot_id` are both required, and `mount_options` is required even though it is optional; `volume create` files therefore get false "Required attribute" errors. Nomad's own `command/asset/volume.csi.hcl` documents that `external_id` must be omitted for create and `snapshot_id`/`clone_id` are create-only. |
| `nomad-dynamic-host-volume` | Dynamic host volume spec | `**/*.nomad.dyn` | `dynamic.RootSchema` | `type = "host"` fixed; `name` required; `plugin_id` optional although required for create; `node_id` optional although required for register; `capability` is required here although Nomad defaults it when omitted. |
| `nomad-variable` | Nomad Variables API spec (`nomad var put -f`) | `**/*.nomad.var` | `variable.RootSchema` | `path`, `namespace`, `items {}`; `items` is optional here but required by Nomad; this is **not** the `-var-file` format used by `nomad job run`. |

Common behavior and differences:

- **Same capabilities for every kind.** Completion, hover, signature help, formatting, and push
  diagnostics are advertised once and work off whichever root schema is selected. There are no
  per-kind settings and no per-kind capabilities.
- **Only the job kind has references, dynamic blocks, and driver-dependent bodies.** The `var.*` /
  `local.*` scopes, `BodyExtensions{DynamicBlocks: true}`, and `DependentBody` driver configs are
  unique to `job.RootSchema`. Agent, ACL, namespace, node pool, quota, volume, and variable files
  have none of those.
- **Formatting is HCL-only.** `hclwrite.Format` is applied to every kind. JSON files cannot be
  formatted, parsed, or validated.
- **Detection is client-dependent.** The server never looks at `.nomad.csi`, `.nomad.var`, `.hcl`,
  etc. The suffix table above comes from the repository's `.zed/settings.json`; VS Code and Neovim
  users get whatever language ID their extension/config sends. A `.hcl` file opened as plain `hcl`
  or `terraform` falls back to the job schema.
- **The fallback is silent.** Any unknown ID becomes a job spec, so a `-var-file`, a Sentinel
  policy, or a volume file opened without the right language ID produces misleading job errors.

Probe results against the current schema (same decoder and validator set the server uses):

- `nomad-csi-volume` with a minimal `volume create` body (no `external_id`, `snapshot_id`, or
  `mount_options`) reports `Required attribute "external_id"`, `Required attribute "snapshot_id"`,
  and `Too few blocks specified for "mount_options"`.
- `nomad-dynamic-host-volume` with `type = "host"`, `name`, `plugin_id`, and `capacity_min` but no
  `capability` reports `Too few blocks specified for "capability"`, although Nomad defaults the
  capability to `single-node-writer` + `file-system`.
- `nomad-acl` with `namespace "default" { policy = "read" }` reports
  `Required attribute "capabilities" not specified`; with only `capabilities` it reports
  `Required attribute "policy" not specified`. Both are valid Nomad policies.
- `nomad-job` applied to a `-var-file` (`dc = "dc1"`) reports two `Unexpected attribute`
  diagnostics and `Too few blocks specified for "job"`.
- `nomad-variable` with `path`, `namespace`, and `items { ... }` is clean.

Missing file kinds:

- **Job variable files** passed to `nomad job run -var-file` (HCL or JSON). They are flat
  assignment files, not the `nomad-variable` schema.
- **JSON job specs** (`nomad job run -json`), including the `{"Job": ...}` wrapper form.
- **JSON or HCL var files** for `-var-file`/`-var-content`.
- **ACL/namespace/node-pool/quota JSON** if the CLI accepts those forms (verify before adding).

### 4.10 Tests, CI, documentation

- No schema tests beyond a few hover/attribute cases.
- No protocol-level tests (initialize, diagnostics, completion, formatting over JSON-RPC).
- No corpus test against real Nomad jobs.
- CI does not run tests.
- `FEATURES.md` will need a compatibility matrix (server version -> Nomad spec version).
- No `LICENSE` file; the project is pre-1.0.

---

## 5. Definition of done

For the "full job spec" milestone:

- [ ] `go test ./...` passes and is enforced in CI on Linux, macOS, and Windows.
- [ ] The spec manifest for Nomad v2.1.1 reports zero unallowlisted differences for job-spec
      bodies (attributes, blocks, labels, types, deprecations).
- [ ] A corpus of at least 30 valid jobs from the Nomad v2.1.1 repository validates with **zero**
      `Unexpected attribute`, `Unexpected block`, or `Missing required attribute` diagnostics.
- [ ] Every enum field listed in 4.4 offers value completion and hover metadata.
- [ ] File-kind detection (WS-01) is extension-aware and never silently treats a non-job file as a
      job.
- [ ] Type and cross-field validators report real errors with correct ranges and severities.
- [ ] `FEATURES.md` and `README.md` state the exact supported Nomad version and known limitations.
- [ ] A tag `v0.1.0` (or the next chosen version) can be cut from that state.

For the extended editor milestone, add:

- [ ] The capabilities listed in 4.6 are implemented or explicitly documented as unsupported.
- [ ] Protocol tests cover every advertised capability.
- [ ] No request path can panic on malformed or partial input.

---

## 6. Roadmap and sequencing

| Milestone | Phases | Outcome | Rough duration |
|---|---|---|---|
| M0 Foundation | FND | Spec pin, manifest, conformance test, corpus, CI, runtime bug fixes | 1 week |
| M1 Spec parity | SPEC | Job-spec schema matches v2.1.1; enums and docs filled in | 2 weeks |
| M2 Validation | VAL | Type/enum/cross-field diagnostics; clean diagnostics pipeline | 1.5 weeks |
| M3 Editor surface | LSP | Symbols, folding, semantic tokens, links, references, rename, code actions, pull diagnostics, formatting | 3 weeks |
| M4 Workspace and JSON | WS | Extension detection, workspace index, variables, settings, JSON jobspec | 2 weeks |
| M5 Other kinds | KIND | Agent, node pool, quota, volumes, namespace parity | 1.5 weeks |
| M6 Release | REL | Docs, license, changelog, release | 0.5 week |

Recommended release points:

- **v0.1.0** after M2: "Nomad 2.1 job-spec parity" (no false positives, real diagnostics).
- **v0.3.0** after M3: editor features.
- **v0.4.0** after M4: workspace and JSON jobspec.
- **v0.5.0 / v1.0.0** after M5/M6, once non-job kinds and docs are complete.

If only the spec-parity outcome matters, stop after M2 and ship v0.1.0.

---

## 7. Task backlog

Task ID scheme: `FND` foundation, `SPEC` job-spec schema, `VAL` validation, `LSP` protocol,
`WS` workspace/JSON, `KIND` other document kinds, `REL` release/documentation.
Sizes: **S** <= 0.5 day, **M** 1-2 days, **L** 3-5 days (rough, one maintainer).

### Phase 0 — Foundation (FND)

#### FND-01 — Pin the reference Nomad version
- **Priority:** P0 · **Size:** S · **Depends:** —
- **Files:** `internal/nomad/version.go` (new), `README.md`, `FEATURES.md`
- **Work**
  - [ ] Add `const SpecVersion = "2.1.1"` and `const SpecDate = "2026-10-29"` (or embed a small
        struct with version, commit/tag, and source URLs).
  - [ ] Surface the spec version in the `initialize` server info or a log line.
  - [ ] Add a compatibility table to `README.md`.
- **Acceptance:** `go test ./...` passes; the version is discoverable in code and docs; changing it
  requires only one edit plus a manifest regeneration.

#### FND-02 — Generate and check in a Nomad spec manifest
- **Priority:** P0 · **Size:** M · **Depends:** FND-01
- **Files:** `tools/specgen/main.go` (new), `internal/schema/testdata/nomad_v2.1.1.json` (new)
- **Work**
  - [ ] Write a small generator that parses the `hcl:"..."` tags in the Nomad `api` package for the
        pinned tag. It must record: struct name, field name, HCL name, kind (attribute/block),
        Go type, optional/required/label, and deprecation comments.
  - [ ] Support a local Nomad checkout path (`-nomad-dir`) and document the command in the tool.
  - [ ] Check the generated manifest into the repository so CI does not need a Nomad checkout.
  - [ ] Add a `go:generate` line or documented `go run ./tools/specgen ...` command.
- **Acceptance:** regenerating from a clean v2.1.1 checkout produces a stable, diff-free manifest;
  the manifest contains the job-spec structs listed in section 11.

#### FND-03 — Conformance test: schema vs manifest
- **Priority:** P0 · **Size:** M · **Depends:** FND-02
- **Files:** `internal/schema/conformance/` (new), `internal/schema/testdata/known_gaps.json` (new)
- **Work**
  - [ ] Map each LSP body schema (job, group, task, service, check, resources, network, volume,
        template, vault, identity, etc.) to its Nomad API struct.
  - [ ] Compare presence, shape, type, and deprecation. Fail on new, missing, or wrong entries.
  - [ ] Use an explicit allowlist (`known_gaps.json`) with a reason and a task ID for every accepted
        difference, and fail when an allowlist entry becomes stale (gap already fixed).
  - [ ] Keep the allowlist small and shrink it to empty as phase 1 completes.
- **Acceptance:** the test fails if any field is added to or removed from the manifest without a
  matching schema change; the allowlist is validated for stale entries.

#### FND-04 — Add a real-job corpus test
- **Priority:** P0 · **Size:** M · **Depends:** FND-03
- **Files:** `internal/schema/testdata/corpus/` (new), `internal/schema/corpus_test.go` (new),
  `NOTICE` (new)
- **Work**
  - [ ] Vendor at least 30 representative `.nomad`/`.nomad.hcl` files from Nomad v2.1.1
        (`command/asset`, `demo/`, `e2e/`), covering groups, services, checks, connect, CSI,
        host volumes, templates, identities, periodic, parameterized, multiregion, and drivers.
  - [ ] Add MPL-2.0 attribution in `NOTICE` and file-level headers where required.
  - [ ] Validate each file with the job schema and fail on `Unexpected attribute`, `Unexpected
        block`, or `Missing required attribute` diagnostics.
  - [ ] Add a few deliberately invalid files with expected diagnostics (for negative testing).
- **Acceptance:** corpus runs in CI in under a few seconds; valid files are clean; invalid files
  produce the expected summaries.

#### FND-05 — CI: tests, vet, race, build
- **Priority:** P0 · **Size:** S · **Depends:** —
- **Files:** `.github/workflows/test.yaml` (new), `makefile`
- **Work**
  - [ ] Add a workflow on push and pull request: `go vet ./...`, `go test -race ./...`,
        `go build ./...` on Linux, macOS, and Windows.
  - [ ] Keep the existing release workflow; do not duplicate the build matrix.
  - [ ] Add a `make test` target.
- **Acceptance:** a failing test fails CI; the workflow is green on the baseline branch.

#### FND-06 — Fix diagnostics and completion conversion blockers
- **Priority:** P0 · **Size:** S · **Depends:** —
- **Files:** `internal/hcl2lsp/convert.go`, `internal/hcl2lsp/convert_test.go` (new)
- **Work**
  - [ ] Map `hcl.Diagnostic.Severity` to `protocol.DiagnosticSeverity`.
  - [ ] Include `Detail` (as a related message, or append to `Message` when `Summary` is empty).
  - [ ] Guard nil `Subject`; fall back to a zero-width range at the file start or the expression
        range.
  - [ ] Set `IsIncomplete` to `!cands.IsComplete`.
  - [ ] Guard nil `TextEdit` and use plain-text insertion when the client lacks snippet support.
  - [ ] Add table tests for parse errors, schema errors without subjects, and completion candidates.
- **Acceptance:** no panic on diagnostics without a subject; severity is correct in the LSP output;
  completion behavior matches `hcl-lang`'s `IsComplete`.

#### FND-07 — Store and document-state safety
- **Priority:** P0 · **Size:** S · **Depends:** —
- **Files:** `internal/store/store.go`, `internal/store/document.go`, `main.go` (or server wiring)
- **Work**
  - [ ] Add a mutex (or a concurrent map) around `Store.files`; all reads and writes must be safe
        under `-race`.
  - [ ] Set `Document.Version` on `didOpen` and `didChange`; expose it with the diagnostics.
  - [ ] Remove `panic` from request handlers; return an error or an empty result instead.
  - [ ] Add a concurrency test that opens/changes/closes documents from multiple goroutines.
- **Acceptance:** `go test -race ./...` is clean; a burst of concurrent requests does not crash the
  server.

#### FND-08 — Repair the baseline test suite
- **Priority:** P0 · **Size:** S · **Depends:** —
- **Files:** `internal/lsp/lsp_test.go`, `internal/hcl2lsp/position_test.go`
- **Work**
  - [ ] Restore or remove the stale `internal/lsp` tests: `CalculateByteOffset`,
        `CollectHoverInfo`, `CollectCompletions`, and `CollectDiagnostics` no longer exist.
        Prefer replacing them with protocol-level tests (LSP-13) over resurrecting the old
        bespoke helpers.
  - [ ] Fix the stale expected offset in `TestConvertProtocolPosition` (the fixture is ASCII, so
        the actual byte offset is correct; update the expectation) or make the test compute the
        expected offset instead of hard-coding it.
  - [ ] Make `go test ./...` green before enabling CI.
- **Acceptance:** `go test ./...` passes on the baseline branch; no test is skipped or deleted
  without a replacement.

### Phase 1 — Job-spec schema parity (SPEC)

> Every task in this phase should add or update a focused test. Tests may live next to the schema
> package or in `internal/schema/conformance`.

#### SPEC-01 — `group` block: add `max_run_duration` and deprecated disconnect fields
- **Priority:** P1 · **Size:** S · **Depends:** FND-03
- **Files:** `internal/schema/job/group.go`, `internal/schema/job/group_test.go` (new)
- **Work**
  - [ ] Add `max_run_duration` (string duration, optional; only meaningful for batch/sysbatch).
  - [ ] Add `max_client_disconnect` and `stop_after_client_disconnect` (string durations) and
        `prevent_reschedule_on_lost` (bool) as `IsDeprecated: true`, with hover text pointing to
        `disconnect.lost_after`, `disconnect.stop_on_client_after`, and `disconnect.replace`.
  - [ ] Add docs links.
- **Acceptance:** a fixture with `max_run_duration = "1h"` is clean; the deprecated fields validate
  but show deprecation warnings; tests cover all four.

#### SPEC-02 — `resources` block: correct existing fields and add missing ones
- **Priority:** P1 · **Size:** S · **Depends:** FND-03
- **Files:** `internal/schema/job/resources.go`, `internal/schema/job/resources_test.go` (new)
- **Work**
  - [ ] Rename `secret` to `secrets` (number; no fabricated default).
  - [ ] Add `disk` and `iops` as deprecated number attributes.
  - [ ] Add a deprecated `network` block that reuses `NetworkSchema`.
  - [ ] Fix docs and examples; remove TODOs.
- **Acceptance:** `secrets = 64`, `disk = 1024`, `iops = 10`, and a `network { mode = "bridge" }`
  block validate cleanly; `secret = 64` reports an unexpected attribute.

#### SPEC-03 — `network` block: shape and enums
- **Priority:** P1 · **Size:** S · **Depends:** FND-03
- **Files:** `internal/schema/job/network.go`, `internal/schema/job/network_test.go` (new)
- **Work**
  - [ ] Remove `image_pull_timeout` (Docker driver only).
  - [ ] Un-deprecate `hostname` (it is documented and valid).
  - [ ] Add `device`, `cidr`, and `ip` after a parse probe confirms `jobspec2` accepts them; mark
        them as undocumented API fields in the hover text.
  - [ ] Turn `mode` into an enum (`host`, `bridge`, `none`, `cni/...`); keep a fallback string for
        `cni/*` patterns or document that completion is partial.
  - [ ] Fix the `ignore_collision` description (currently copied from image-pull text).
- **Acceptance:** fixtures for `mode`, `dns`, `cni`, `port`, `hostname` are clean; the removed
  attribute is not offered; tests cover the enum completion.

#### SPEC-04 — `constraint`: operators and shorthand attributes
- **Priority:** P1 · **Size:** S · **Depends:** FND-03
- **Files:** `internal/schema/job/constraint.go`, `internal/schema/job/constraint_test.go` (new)
- **Work**
  - [ ] Add the missing `set_contains_all` operator value.
  - [ ] Add `is_set` and `is_not_set` shorthand attributes only after a parse probe shows that
        `jobspec2` honors them (they are declared in `constraintSpec` but may be ignored); keep the
        existing shorthand attributes.
  - [ ] Confirm the operator enum and the `value` required/optional semantics against
        `jobspec2/hcl_conversions.go`; update hover text where it is wrong.
- **Acceptance:** every operator in the docs and in `jobspec2` is offered by completion; a constraint
  with each shorthand validates; invalid operator values are reported by the enum validator (VAL-02).

#### SPEC-05 — `service` and `check`: fill gaps and add enums
- **Priority:** P1 · **Size:** M · **Depends:** FND-03
- **Files:** `internal/schema/job/service.go`, `internal/schema/job/check.go`,
  `internal/schema/job/service_test.go` (new)
- **Work**
  - [ ] Add the `header` block to `check` (`AnyAttribute` with a `list(string)` constraint).
  - [ ] Add `advertise` and `notes` after a parse probe; document them as API fields.
  - [ ] Add enums for `check.type` (`http`, `tcp`, `script`, `grpc`), `protocol`
        (`http`, `https`), `address_mode`, `initial_status`, `on_update`, `expose`.
  - [ ] Add enums for `service.address_mode`, `service.on_update`, and `service.kind` where the
        value set is stable.
  - [ ] Decide on `service.check_restart` (API-only field): verify, then add or document why not.
  - [ ] Correct the `service` and `check` docs links.
- **Acceptance:** a check with a `header { Authorization = ["..."] }` block validates; enum
  completion offers all documented values; tests cover both.

#### SPEC-06 — `identity` block
- **Priority:** P1 · **Size:** S · **Depends:** FND-03
- **Files:** `internal/schema/job/identity.go`, `internal/schema/job/identity_test.go` (new)
- **Work**
  - [ ] Add `extra_claims` (list of strings).
  - [ ] Add `service_name` after verification; mark undocumented if needed.
  - [ ] Fix the duplicated/truncated `filepath` and `ttl` descriptions.
  - [ ] Add `change_mode` enum (`noop`, `restart`, `signal`).
- **Acceptance:** hover text has no duplicated fragments; `extra_claims = ["foo"]` is clean.

#### SPEC-07 — `logs` and `change_script`
- **Priority:** P1 · **Size:** S · **Depends:** FND-03
- **Files:** `internal/schema/job/logs.go`, `internal/schema/job/change_script.go`,
  tests for both
- **Work**
  - [ ] Add `logs.enabled` as deprecated (replacement: `disabled`).
  - [ ] Fix the `logs.disabled` description (it currently says "should be enabled").
  - [ ] Add `change_script.run_on_first_render` (bool).
- **Acceptance:** `enabled = true` validates with a deprecation warning; `run_on_first_render` is
  accepted and documented.

#### SPEC-08 — `migrate`, `vault`, and `template`
- **Priority:** P1 · **Size:** S · **Depends:** FND-03
- **Files:** `internal/schema/job/migrate.go`, `internal/schema/job/vault.go`,
  `internal/schema/job/template.go`, tests
- **Work**
  - [ ] Rename `migrate.health_checks` to `health_check`; add the enum
        (`checks`, `task_states`, `manual`).
  - [ ] Mark `vault.policies` deprecated; add a replacement hint (`role`).
  - [ ] Improve `template.vault_grace` text and link; keep the deprecation.
- **Acceptance:** `health_check = "task_states"` is clean; the old name is not offered; deprecation
  warnings point at the replacement.

#### SPEC-09 — Job, UI, artifact, multiregion, periodic, scaling fixes
- **Priority:** P1 · **Size:** M · **Depends:** FND-03
- **Files:** `internal/schema/job/job.go`, `ui.go`, `artifact.go`, `multiregion.go`, `periodic.go`,
  `scaling.go`, tests
- **Work**
  - [ ] Remove `vault_token` and `consul_token` (removed in Nomad 2.x), or keep them deprecated
        only if a compatibility mode is explicitly wanted.
  - [ ] Un-deprecate `ui.description`; model `ui.link` with `label` and `url` strings.
  - [ ] Change `artifact.chown` to bool with default `false`.
  - [ ] Change `multiregion.strategy.on_failure` to a string enum (`""`, `fail_all`, `fail_local`).
  - [ ] Change `periodic.cron` to string; keep `crons` as list(string).
  - [ ] Change `scaling.min` and `scaling.max` to numbers (keep `max` required).
  - [ ] Add `scaling.type` if it is part of the public spec; otherwise document the omission.
- **Acceptance:** each corrected field passes a positive and a negative test; `jobspec2`-valid
  examples in the corpus are clean.

#### SPEC-10 — Model map-typed blocks as blocks
- **Priority:** P1 · **Size:** L · **Depends:** FND-03
- **Files:** `internal/schema/job/{artifact,service,sidecar_service,sidecar_task,secret,volume,gateway}.go`,
  tests
- **Work**
  - [ ] Convert `artifact.options` and `artifact.headers` to blocks with arbitrary string
        attributes.
  - [ ] Convert `service.tagged_addresses` to a block.
  - [ ] Convert `sidecar_service.meta` to a block.
  - [ ] Convert `sidecar_task.config`, `env`, and `meta` to blocks.
  - [ ] Convert `secret.env` to a block.
  - [ ] Convert `proxy.config`, `upstream.config`, and `gateway.proxy.config` to blocks.
  - [ ] Replace `volume.mount_options` with a block containing `fs_type` (string) and
        `mount_flags` (list(string)).
  - [ ] Add the `check.header` block (also in SPEC-05) if not already done.
  - [ ] For `job`/`group`/`task` `env` and `meta`, test both block and object forms; decide on
        support (see risks) and document it.
- **Acceptance:** fixtures using the block form of every listed field produce no diagnostics; the
  object form of `env`/`meta` either works or is documented as unsupported.

#### SPEC-11 — Enable `dynamic` blocks in every job body
- **Priority:** P1 · **Size:** S · **Depends:** FND-03
- **Files:** `internal/schema/job/schema.go`, all job body schemas, tests
- **Work**
  - [ ] Add a helper that sets `Extensions{DynamicBlocks: true}` on every body schema used under
        `job`, or set it explicitly in each body.
  - [ ] Test `dynamic "service"` inside `group`, `dynamic "env"` inside `task`, and `dynamic
        "group"` at the job level.
- **Acceptance:** no "Unexpected block dynamic" diagnostic in any of those positions; completion
  inside a dynamic block still works.

#### SPEC-12 — Enum completion for core job/group/task fields
- **Priority:** P1 · **Size:** M · **Depends:** SPEC-01..11
- **Files:** `internal/schema/job/*.go`, tests
- **Work**
  - [ ] Replace `LiteralType{cty.String}` with `LiteralValue` sets for:
        `job.type`, `restart.mode`, `reschedule.delay_function`, `migrate.health_check`,
        `update.health_check`, `network.mode`, `lifecycle.hook`, `template.change_mode`,
        `vault.change_mode`, `identity.change_mode`, `artifact.mode`, `csi_plugin.type`,
        `volume.type`, `volume.access_mode`, `volume.attachment_mode`, `multiregion on_failure`.
  - [ ] Keep a documented escape hatch for values that cannot be enumerated (for example
        `network.mode = "cni/..."`).
- **Acceptance:** completion at each field offers the documented values; hover shows the value list;
  the schema still accepts expressions (`var.x`).

#### SPEC-13 — Enum completion for service/check/connect/gateway fields
- **Priority:** P1 · **Size:** M · **Depends:** SPEC-05
- **Files:** `internal/schema/job/{service,check,connect,sidecar_service,gateway}.go`, tests
- **Work**
  - [ ] Enum: service `provider` (already), `address_mode`, `on_update`; check `type`, `protocol`,
        `address_mode`, `initial_status`, `on_update`; gateway `envoy_dns_discovery_type`, TLS
        min/max versions; connect `native` remains bool.
  - [ ] Review the enum sets against the current docs and the `api` constants.
- **Acceptance:** value completion and hover metadata exist for each field; tests cover a sample.

#### SPEC-14 — Documentation, hover, and link quality
- **Priority:** P1 · **Size:** M · **Depends:** SPEC-01..13
- **Files:** all `internal/schema/job/*.go`, `internal/schemaUtils/*`
- **Work**
  - [ ] Replace every placeholder description (`ui docs`, `secret docs`, `scaling docs`,
        `action docs`, empty `network.mode`, missing `multiregion.region` description).
  - [ ] Add a docs URL to every job-spec block schema using `DocsLink`/`HoverURL`; use one helper.
  - [ ] Mark Enterprise-only fields consistently.
  - [ ] Fix broken/duplicated text (identity `filepath`/`ttl`, `ignore_collision`).
  - [ ] Add examples to at least the high-traffic blocks (`job`, `group`, `task`, `service`,
        `artifact`, `template`, `vault`).
- **Acceptance:** a grep for known placeholder strings returns nothing; every job-spec block has a
  description and a docs link; hover smoke tests pass.

#### SPEC-15 — Job-level `task` block and variable-file refinements
- **Priority:** P2 · **Size:** S · **Depends:** SPEC-01
- **Files:** `internal/schema/job/job.go`, `internal/schema/job/schema.go`,
  `internal/schema/job/variable.go`, `variables.go`
- **Work**
  - [ ] Add `task` blocks to `JobSchema` (label required); document that Nomad wraps them in an
        implicit group.
  - [ ] Verify the `variable` `type` handling for `optional()` object attributes; add tests for
        `variables` and `variable` blocks.
- **Acceptance:** a job with a direct `task` block validates; variable type tests cover simple
  types, objects, and `optional()`.

#### SPEC-16 — Per-body schema test suite
- **Priority:** P1 · **Size:** M · **Depends:** SPEC-01..14
- **Files:** `internal/schema/job/*_test.go` (new)
- **Work**
  - [ ] For each body, add a table test with a minimal valid snippet and one invalid snippet.
  - [ ] Assert diagnostics: no unexpected/missing-required for valid; the expected summary for
        invalid.
  - [ ] Assert completion lists block/attribute names for each body.
- **Acceptance:** every job-spec body has at least one positive and one negative test; the suite
  runs in CI.

### Phase 2 — Static validation (VAL)

#### VAL-01 — Attribute type validation
- **Priority:** P1 · **Size:** M · **Depends:** FND-03, SPEC-09
- **Files:** `internal/validators/attribute_type.go`, `internal/store/path_reader.go`,
  tests
- **Work**
  - [ ] Repair the existing validator: it casts `nodeSchema` without checking, ignores expression
        errors, and only handles `LiteralType`.
  - [ ] Support `LiteralType`, `OneOf`, `AnyExpression`, `List`, `Map`, `Set`, `Object`, `Tuple`,
        and `DynamicPseudoType`; use `cty` conversion rules where appropriate.
  - [ ] Skip validation when the expression cannot be evaluated statically (functions, references,
        unknown values); do not report false positives.
  - [ ] Set `Severity`, `Summary`, and `Detail` so the LSP conversion can render it.
  - [ ] Register the validator in `Store.PathContext` and test:
        `datacenters = "dc1"` must report a type error; `periodic.cron = ["x"]` must report a type
        error; `scaling.min = "1"` must report a type error.
- **Acceptance:** the three negative cases above report exactly one type diagnostic each; valid
  expressions and dynamic values are clean.

#### VAL-02 — Allowed-value (enum) validation
- **Priority:** P2 · **Size:** S · **Depends:** VAL-01, SPEC-12/13
- **Files:** `internal/validators/literal_value.go` (new), tests
- **Work**
  - [ ] For `schema.LiteralValue`/`OneOf`-of-literal constraints, report values outside the set.
  - [ ] Skip expressions and unknown values.
  - [ ] Use the same message style as the rest of the server.
- **Acceptance:** `job.type = "services"` reports an invalid value; `job.type = var.type` does not.

#### VAL-03 — Cross-field and semantic rules
- **Priority:** P2 · **Size:** L · **Depends:** VAL-01
- **Files:** `internal/validators/job_rules.go` (new), tests
- **Work**
  - [ ] `template`: exactly one of `source`/`data`; `change_mode = "script"` requires
        `change_script.command`.
  - [ ] `volume`: `per_alloc` and `sticky` are mutually exclusive; CSI requires
        `access_mode`/`attachment_mode`; host volumes do not accept CSI-only fields.
  - [ ] `disconnect`: `lost_after` and `stop_on_client_after` are mutually exclusive.
  - [ ] `resources`: `cores` and `cpu` are mutually exclusive.
  - [ ] `group.max_run_duration`: only valid for batch/sysbatch jobs (may require parent context).
  - [ ] `check`: `http` requires `path`; `script` requires `command`; port checks require a port;
        `expose` requires `http`/`grpc` and a name.
  - [ ] Duplicate block labels within a parent (group names, task names, volume names, service
        names as applicable).
  - [ ] `driver` is required in every task; task must have a name label.
- **Acceptance:** each rule has a positive and a negative fixture; messages are actionable and
  ranges point at the offending value.

#### VAL-04 — Deprecation and unknown-driver warnings
- **Priority:** P2 · **Size:** S · **Depends:** SPEC-07/08, VAL-05
- **Files:** `internal/validators/*`, `internal/schemaUtils/*`
- **Work**
  - [ ] Report deprecated attributes/blocks with a warning severity and a replacement hint.
  - [ ] Tag diagnostics with `protocol.DiagnosticTagDeprecated` where supported.
  - [ ] Warn (not error) for non-built-in driver names; keep the config body unvalidated.
- **Acceptance:** deprecated fields produce warnings, not errors; a `podman` task is not an error.

#### VAL-05 — Diagnostics transport quality
- **Priority:** P1 · **Size:** M · **Depends:** FND-06
- **Files:** `internal/lsp/handlers.go`, `internal/hcl2lsp/convert.go`, tests
- **Work**
  - [ ] Run the same validation pipeline on `didOpen` and `didChange` (including undefined
        variables).
  - [ ] Include the document version in `publishDiagnostics`.
  - [ ] Clear diagnostics on `didClose` (publish an empty list) and on `didSave` if validation
        settings are enabled.
  - [ ] De-duplicate diagnostics and sort them by range.
  - [ ] Add a short debounce for `didChange` (for example 150-300 ms) or make it configurable.
  - [ ] Do not log full parameter payloads at info level.
- **Acceptance:** diagnostics are identical after open and after an edit that changes nothing;
  closing a file clears its problems; a large file does not validate on every keystroke without
  debounce.

#### VAL-06 — Reference and variable validation
- **Priority:** P2 · **Size:** M · **Depends:** VAL-05
- **Files:** `internal/references/references.go`, `internal/validation/main.go`, `internal/store/*`
- **Work**
  - [ ] Add built-in reference targets for `attr.*`, `meta.*`, `node.*`, and documented `NOMAD_*`
        values, with completion and hover.
  - [ ] Handle `variables` blocks and variable defaults; do not report defaults as undeclared.
  - [ ] Support external variable files if WS-03 is enabled; otherwise document the limitation in
        the diagnostic text ("declare it in this file or pass -var-file").
  - [ ] Ensure `var.*`/`local.*` completion works inside all job bodies.
- **Acceptance:** valid `var.*`/`local.*` references are clean; an undeclared reference produces one
  diagnostic; built-in references complete.

#### VAL-07 — Validation fixtures and negative corpus
- **Priority:** P2 · **Size:** M · **Depends:** VAL-01..06
- **Files:** `internal/schema/testdata/invalid/` (new), tests
- **Work**
  - [ ] Add one fixture per rule, with the expected diagnostic summary, severity, and range.
  - [ ] Add a "no false positives" fixture set for common valid jobs.
- **Acceptance:** every validator has at least one fixture; CI catches regressions.

### Phase 3 — Editor surface (LSP)

> These tasks are independent of spec parity. They can ship in any order after LSP-01.

#### LSP-01 — Lifecycle, capabilities, encoding, and incremental sync
- **Priority:** P2 · **Size:** L · **Depends:** FND-07
- **Files:** `internal/lsp/lsp.go`, `internal/lsp/handlers.go`, `internal/store/*`, `main.go`
- **Work**
  - [ ] Implement `initialized` (no error), `exit` (terminate), and correct `shutdown` semantics.
  - [ ] Route notifications without replying with errors; unknown requests return method-not-found.
  - [ ] Advertise and honor `positionEncoding` (default UTF-16); fix position conversion to count
        UTF-16 code units, including the end-of-file position.
  - [ ] Implement incremental sync (`TextDocumentSyncKindIncremental`) and apply range edits; keep
        full sync as a fallback if the client does not support it.
  - [ ] Handle `didSave` and update the stored version.
  - [ ] Track client capabilities (snippets, semantic tokens, hierarchical symbols, pull diagnostics)
        and gate features accordingly.
  - [ ] Advertise workspace folders, watched files, and `workspace/configuration` support.
- **Acceptance:** protocol tests cover initialize -> initialized -> open -> change -> save -> close ->
  shutdown -> exit; no method returns an error for a notification; UTF-16 positions are correct for
  non-BMP characters.

#### LSP-02 — Completion quality
- **Priority:** P1 · **Size:** M · **Depends:** FND-06, SPEC-12/13
- **Files:** `internal/lsp/handlers.go`, `internal/hcl2lsp/convert.go`, tests
- **Work**
  - [ ] Add trigger characters (`=`, `.`, `"`, `{`, `(`, `,` where appropriate).
  - [ ] Fix `IsIncomplete`, nil `TextEdit`, and snippet/plain-text selection.
  - [ ] Map `lang.CandidateKind` to `protocol.CompletionItemKind` with a readable table (not magic
        numbers).
  - [ ] Implement `completionItem/resolve` using `ResolveCandidate` (detail + documentation +
        additional edits).
  - [ ] Add label completion for block labels (for example task/group/volume names in references).
  - [ ] Add value completion for enums (shared with SPEC-12/13).
- **Acceptance:** completion works at a block body, attribute value, label, and reference position;
  the client never receives an incomplete list flagged as complete.

#### LSP-03 — Document symbols
- **Priority:** P2 · **Size:** S · **Depends:** LSP-01
- **Files:** `internal/lsp/*`, `internal/hcl2lsp/symbols.go` (new)
- **Work**
  - [ ] Use `PathDecoder.SymbolsInFile`; map blocks to `SymbolKind` values (job, group, task,
        service, volume, etc.) and include labels in the name.
  - [ ] Support hierarchical symbols when the client supports them; flat otherwise.
- **Acceptance:** a job with nested groups/tasks returns a tree with correct ranges; empty files
  return an empty list.

#### LSP-04 — Folding ranges
- **Priority:** P2 · **Size:** S · **Depends:** LSP-01
- **Files:** `internal/lsp/folding.go` (new), tests
- **Work**
  - [ ] Fold block bodies, object/list literals, multiline strings, and comment runs.
  - [ ] Do not fold single-line blocks.
  - [ ] Use `FoldingRangeKind` (`comment`, `region`, `imports` as appropriate).
- **Acceptance:** nested blocks produce nested folds; a one-line `group "x" {}` produces none.

#### LSP-05 — Semantic tokens
- **Priority:** P3 · **Size:** M · **Depends:** LSP-01
- **Files:** `internal/lsp/semantic_tokens.go` (new), tests
- **Work**
  - [ ] Use `SemanticTokensInFile`; define the legend and encode deltas.
  - [ ] Map token types (keyword, string, number, bool, function, variable, property, comment, type).
  - [ ] Advertise `semanticTokensProvider` (full, with delta optional).
- **Acceptance:** a representative job produces valid, non-overlapping tokens; clients render
  syntax highlighting without errors.

#### LSP-06 — Document links and code lenses
- **Priority:** P3 · **Size:** S · **Depends:** LSP-01
- **Files:** `internal/lsp/links.go` (new), tests
- **Work**
  - [ ] Use `LinksInFile` for artifact/source URLs and any schema `DocsLink` metadata.
  - [ ] Use `CodeLensesForFile` for documentation links (if the schema populates them).
  - [ ] Advertise `documentLinkProvider` and `codeLensProvider` with resolve support if needed.
- **Acceptance:** artifact URLs become clickable; code lenses resolve to the docs URL.

#### LSP-07 — Definition and references
- **Priority:** P2 · **Size:** M · **Depends:** LSP-01, VAL-06
- **Files:** `internal/lsp/references.go` (new), tests
- **Work**
  - [ ] Use `ReferenceTargetsForOriginAtPos` for `textDocument/definition` (var/local and block
        labels where targets exist).
  - [ ] Use `ReferenceOriginsTargetingPos` for `textDocument/references` (include declaration flag).
  - [ ] Support both HCL and JSON files.
- **Acceptance:** go-to-definition on `var.dc` jumps to the `variable "dc"` block; find-references
  returns all origins.

#### LSP-08 — Rename and prepare rename
- **Priority:** P3 · **Size:** M · **Depends:** LSP-07
- **Files:** `internal/lsp/rename.go` (new), tests
- **Work**
  - [ ] Rename `var.*`/`local.*` references and declarations (and, where safe, block labels used by
        references).
  - [ ] Implement `prepareRename` and reject positions that are not renameable.
  - [ ] Return a workspace edit with all changes in open files.
- **Acceptance:** renaming a variable updates every reference; renaming a label updates all
  references or is refused with a clear message.

#### LSP-09 — Code actions and quick fixes
- **Priority:** P2 · **Size:** L · **Depends:** VAL-05, LSP-07
- **Files:** `internal/lsp/code_actions.go` (new), `internal/hcl2lsp/diagnostics.go`, tests
- **Work**
  - [ ] Give diagnostics stable codes (for example `schema/unexpected-attribute`,
        `schema/missing-required`, `validation/type`, `validation/enum`, `schema/deprecated`).
  - [ ] Implement quick fixes:
    - remove an unexpected attribute/block;
    - add a missing required attribute with a placeholder;
    - replace a deprecated field with its replacement (same or moved body);
    - declare an undeclared `var.*` in a `variables` block;
    - offer "did you mean ..." for unknown attributes using candidate names.
  - [ ] Add a "Format document" action.
  - [ ] Advertise `codeActionProvider` with the supported kinds and `resolveProvider` if needed.
- **Acceptance:** each quick fix applies to the diagnostic it came from and produces valid HCL;
  tests cover apply-and-revalidate.

#### LSP-10 — Pull diagnostics
- **Priority:** P3 · **Size:** M · **Depends:** VAL-05
- **Files:** `internal/lsp/diagnostics.go` (new), settings
- **Work**
  - [ ] Advertise `diagnosticProvider` (`interFileDependencies=false`,
        `workspaceDiagnostics=false` initially) and implement `textDocument/diagnostic` with
        `unchanged` support via document version.
  - [ ] Keep push diagnostics as a fallback; add a setting `nomad-ls.diagnostics.mode = push|pull`.
  - [ ] Send `workspace/diagnostic/refresh` when a file's diagnostics change in pull mode.
- **Acceptance:** a client that supports pull diagnostics receives a full report; a pull client does
  not get duplicate push notifications when configured for pull.

#### LSP-11 — Range and on-type formatting
- **Priority:** P3 · **Size:** M · **Depends:** LSP-01
- **Files:** `internal/lsp/handlers.go`, `internal/lsp/format.go` (new), tests
- **Work**
  - [ ] Implement `textDocument/rangeFormatting` for the selected block(s).
  - [ ] Implement `textDocument/onTypeFormatting` for `}` and newline (optional but useful).
  - [ ] Honor `FormattingOptions` (`tabSize`, `insertSpaces`) by translating HCL output, or
        document that HCL canonical formatting wins.
- **Acceptance:** range formatting changes only the selected block; full-document formatting stays
  backward compatible.

#### LSP-12 — Inlay hints and selection ranges (optional)
- **Priority:** P4 · **Size:** M · **Depends:** LSP-01
- **Files:** `internal/lsp/inlay_hints.go`, `selection_range.go` (new)
- **Work**
  - [ ] Inlay hints for schema defaults and missing required attributes (sparingly; respect client
        settings).
  - [ ] Selection ranges for blocks, attributes, and expressions.
- **Acceptance:** hints can be disabled by the client; selection ranges grow through the AST.

#### LSP-13 — Protocol test harness
- **Priority:** P1 · **Size:** M · **Depends:** FND-05
- **Files:** `internal/lsp/protocol_test.go` (new), `internal/lsp/testserver/` (new)
- **Work**
  - [ ] Start the server over an in-memory or pipe transport in tests.
  - [ ] Provide helpers for `initialize`, notifications, requests, and capability snapshots.
  - [ ] Add golden tests for advertised capabilities and a few end-to-end flows.
- **Acceptance:** every advertised capability has at least a smoke test; a capability regression
  fails CI.

### Phase 4 — Workspace and JSON (WS)

#### WS-01 — Language and file-kind detection
- **Priority:** P2 · **Size:** M · **Depends:** LSP-01
- **Files:** `internal/languages/*`, `internal/lsp/handlers.go`, `.zed/settings.json`, README
- **Work**
  - [ ] Define the supported suffixes explicitly: `.nomad`, `.nomad.hcl`, `.nomad.acl`,
        `.nomad.agent`, `.nomad.csi`, `.nomad.dyn`, `.nomad.ns`, `.nomad.np`, `.nomad.rq`,
        `.nomad.var`, `.nomad.vars`, `.vars.hcl`, `.nomad.json`, `.json`.
  - [ ] Apply the precedence: known `languageId` > file extension > content sniffing > clear
        "unsupported file kind" error.
  - [ ] Content sniffing rules: `job`/`variable`/`locals`/`variables` -> job; `node_pool` ->
        node pool; `limit`/`region_limit` -> quota; `namespace` with `policy`/`capabilities` ->
        ACL; `namespace` with `name` -> namespace; `type = "csi"|"host"` -> volume;
        `path` + `items` -> variable; agent-only fields (`data_dir`, `client`, `server`,
        `bind_addr`) -> agent.
  - [ ] Stop silently falling back to the job schema for unknown IDs; return a clear error or use
        the path mapping.
- **Acceptance:** an `agent.hcl` opened with `languageId = "hcl"` gets the agent schema; a
  `.nomad.csi` file gets the CSI schema; a `-var-file` does not become a job; an unknown file gets
  a clear "unsupported" message rather than job diagnostics.

#### WS-02 — Workspace index, variable files, and watched files
- **Priority:** P3 · **Size:** L · **Depends:** WS-01
- **Files:** `internal/store/*`, `internal/lsp/workspace.go` (new), settings
- **Work**
  - [ ] Index `.nomad`/`.nomad.hcl` files in workspace folders (on initialize and on watched-file
        changes), not just open buffers.
  - [ ] Load variable files (`*.vars.hcl` by default, configurable) and treat their variables as
        declared.
  - [ ] Register file watchers via `client/registerCapability`.
  - [ ] Keep memory bounded: parse on demand, cache by mtime/version, invalidate on change/close.
- **Acceptance:** a `var` declared in a variable file is not reported as undeclared; editing the
  variable file refreshes diagnostics in the job file; no stale entries after close.

#### WS-03 — Settings and `didChangeConfiguration`
- **Priority:** P2 · **Size:** M · **Depends:** LSP-01
- **Files:** `internal/config/` (new), `internal/lsp/handlers.go`, README
- **Work**
  - [ ] Define a settings model: diagnostics mode, debounce, variable files, validation toggles,
        driver config strictness, formatting options.
  - [ ] Pull settings via `workspace/configuration` and handle `didChangeConfiguration`.
  - [ ] Document each setting with defaults and examples.
- **Acceptance:** changing a setting takes effect without a restart (or documents that it requires
  one); invalid values fall back to defaults with a warning.

#### WS-04 — JSON jobspec parsing and schema mapping
- **Priority:** P3 · **Size:** L · **Depends:** WS-01, LSP-01
- **Files:** `internal/store/document.go`, `internal/languages/*`, `internal/schema/job/json.go` (new)
- **Work**
  - [ ] Detect JSON jobspec (`languageId = nomad-job-json`, extension, or content).
  - [ ] Parse with `hcl/v2/json`; support both the bare Job object and the `{"Job": {...}}`
        wrapper.
  - [ ] Map the JSON shape to the existing schema (blocks become objects/arrays; block labels are
        object keys).
  - [ ] Reuse validation, hover, completion, and diagnostics.
- **Acceptance:** a real JSON jobspec from `nomad job run -json` parses and validates; `Job`
  wrapper and bare forms both work.

#### WS-05 — JSON feature coverage and formatting
- **Priority:** P3 · **Size:** M · **Depends:** WS-04
- **Files:** `internal/lsp/*`, tests
- **Work**
  - [ ] Make formatting use `json.Indent`/`json.MarshalIndent` for JSON files.
  - [ ] Ensure completion, hover, symbols, and links work with JSON.
  - [ ] Add fixtures and negative tests.
- **Acceptance:** JSON formatting does not corrupt the document; completion inside a JSON object
  offers schema keys.

#### WS-06 — Performance and benchmarks
- **Priority:** P4 · **Size:** M · **Depends:** WS-02
- **Files:** benchmarks, CI (optional job)
- **Work**
  - [ ] Benchmark open/change/complete for a 1k-line job and a workspace with 100 files.
  - [ ] Cache decoded schemas; avoid re-walking on every request.
  - [ ] Add a regression threshold (for example p95 completion under 100 ms on CI hardware).
- **Acceptance:** benchmarks are checked in and run manually or in a non-blocking CI job.

### Phase 5 — Other document kinds (KIND)

#### KIND-01 — Node pool: fix `scheduler_config` and add `batch_queue`
- **Priority:** P2 · **Size:** M · **Depends:** FND-03
- **Files:** `internal/schema/node-pool/*`
- **Work**
  - [ ] Replace the copied `scheduler_config` body with `scheduler_algorithm` (enum
        `binpack`/`spread`) and `memory_oversubscription_enabled` (bool).
  - [ ] Add the experimental Nomad 2.1 `batch_queue` block: `constraint_timeout` (duration),
        `fifo {}`, `dynamic_priority { calc_interval, tenant_fairshare { tenant_type,
        metadata_key, cpu_weight, memory_weight, exclude_alloc_statuses }, age { weight, max },
        job_size { cpu_weight, cpu_max, memory_weight, memory_max } }`.
  - [ ] Mark `batch_queue` experimental in the hover text.
- **Acceptance:** node-pool fixtures from the docs validate; `batch_queue` is discoverable; no
  false "unexpected" diagnostics.

#### KIND-02 — Resource quota parity
- **Priority:** P3 · **Size:** M · **Depends:** FND-03
- **Files:** `internal/schema/resource-quota/*`
- **Work**
  - [ ] Add `secrets` and the `numa` block to `region_limit`.
  - [ ] Fill the `node_pool` block body (`cpu`, `cores`, `memory`, `memory_max`, `device`, `numa`,
        `secrets`, `storage`).
  - [ ] Support `constraint`/`affinity` in quota devices if `jobspec2` accepts them.
  - [ ] Add deprecated `variables_limit` at the `limit` level.
- **Acceptance:** a quota with `secrets`, `numa`, and a named `node_pool` block validates.

#### KIND-03 — Agent configuration parity
- **Priority:** P3 · **Size:** L · **Depends:** FND-02
- **Files:** `internal/schema/agent/*`
- **Work**
  - [ ] Add root `http_disable_http2` and `http_disable_websocket_origin_check`.
  - [ ] Add the missing `client` fields listed in 4.8 and their blocks
        (`nomad_service_discovery`, `reservable_cores`, port ranges, `default_ineligible`,
        `network_speed`, `log_file`).
  - [ ] Add the missing `server` fields (`protocol_version`, `plan_apply_pipeline`,
        `deploy_query_rate_limit`, `log_file`).
  - [ ] Add `telemetry.disable_rpc_rate_metrics_labels`.
  - [ ] Re-check Nomad 2.1 removals (top-level `server.retry_*`/`start_join` are removed; the
        `server_join` block keeps its fields).
- **Acceptance:** the agent manifest conformance test is clean (or the allowlist explains every
  difference).

#### KIND-04 — Namespace spec audit
- **Priority:** P4 · **Size:** S · **Depends:** FND-02
- **Files:** `internal/schema/namespace/*`
- **Work**
  - [ ] Run the conformance test for the namespace spec and fix any differences.
  - [ ] Add golden tests for `meta`, `capabilities`, `node_pool_config`, `vault`, and `consul`.
- **Acceptance:** the namespace kind has a manifest check and at least one positive/negative test.

#### KIND-05 — Cross-kind corpus tests
- **Priority:** P4 · **Size:** S · **Depends:** KIND-01..04, KIND-06..09
- **Files:** `internal/schema/testdata/corpus/*`
- **Work**
  - [ ] Add representative agent, namespace, node-pool, quota, ACL, CSI, dynamic-host-volume,
        variable, and job-var files from the Nomad docs.
  - [ ] Validate with the appropriate schema and assert no unexpected diagnostics.
- **Acceptance:** every non-job kind has at least one corpus file.

#### KIND-06 — Job variable files (`-var-file`)
- **Priority:** P3 · **Size:** M · **Depends:** WS-01
- **Files:** `internal/languages/const.go`, `internal/schema/job/vars.go` (new),
  `internal/schema/schema.go`, tests
- **Work**
  - [ ] Add a `nomad-job-vars` language ID (and keep `nomad-variable` for the Variables API).
  - [ ] Schema: `AnyAttribute` only, with a dynamic expression constraint; no blocks.
  - [ ] Accept HCL and, if WS-04 lands, JSON var files (`-var-file` supports both).
  - [ ] Map `.vars.hcl`, `.nomad.vars`, and `.hcl` (only when the content is a flat assignment
        file) to this kind.
  - [ ] Test that `dc = "dc1"` validates cleanly and does not report a missing `job` block.
- **Acceptance:** a var file with flat assignments is clean; a job spec is not misdetected as a var
  file; workspace variable loading (WS-02) can consume the same schema.

#### KIND-07 — Volume kinds and create/register semantics
- **Priority:** P2 · **Size:** M · **Depends:** FND-03, KIND-05
- **Files:** `internal/schema/volume/{csi,dynamic}/*`, `internal/languages/*`,
  `internal/schema/volume/root.go` (new), tests
- **Work**
  - [ ] Introduce a single `nomad-volume` language ID whose body is selected by the `type`
        attribute (`csi` or `host`), while keeping the existing two IDs as aliases for editor
        compatibility.
  - [ ] Fix required flags using Nomad's `command/asset/volume.csi.hcl` and `volume.host.hcl` as
        the reference: CSI `external_id` is register-only, `snapshot_id`/`clone_id` are
        create-only, `mount_options` is optional, `capability` is required for CSI; dynamic host
        `plugin_id` is required for create, `node_id`/`host_path` for register, and `capability`
        is optional with a documented default (`single-node-writer` + `file-system`).
  - [ ] Since a static file cannot know `create` vs `register`, add a setting
        `nomad-ls.volume.mode = create|register|auto` (default `auto`), or infer from the
        presence of `external_id`/`host_path` and document the ambiguity.
  - [ ] Add type-specific rule validation (reject CSI-only `clone_id` on host volumes, reject
        `host_path` on CSI volumes).
  - [ ] Add positive/negative fixtures for CSI create, CSI register, host create, host register.
- **Acceptance:** all four fixtures validate with no false required-attribute errors; a host
  volume in a CSI body is flagged; the `type` value controls completion.

#### KIND-08 — ACL policy schema corrections
- **Priority:** P2 · **Size:** M · **Depends:** FND-03
- **Files:** `internal/schema/acl/*`, tests
- **Work**
  - [ ] Model `capabilities` as a list of strings (with value completion for each capability)
        instead of a single value.
  - [ ] Make `policy` and `capabilities` optional in `namespace`, `node_pool`, `host_volume`,
        `operator`, and `sentinel`; Nomad accepts either or both.
  - [ ] Add the missing label to the `variables.path` block (`path "foo/*" { ... }`).
  - [ ] Require at least one top-level policy block (Nomad rejects an empty policy).
  - [ ] Keep `policy` required for `agent`, `node`, `quota`, and `plugin` (Nomad requires it).
  - [ ] Validate all capability values from `acl/policy.go`; add tests.
- **Acceptance:** `namespace "default" { policy = "read" }`, `namespace "default" { capabilities =
  ["read-job"] }`, and a `variables { path "foo/*" { capabilities = ["read"] } }` block are clean;
  an empty file reports a diagnostic; `capabilities` completion offers list elements.

#### KIND-09 — Nomad Variables spec: required `items` and naming
- **Priority:** P3 · **Size:** S · **Depends:** FND-03
- **Files:** `internal/schema/variable/schema.go`, `internal/languages/const.go`, docs
- **Work**
  - [ ] Mark `items` as required (`MinItems: 1`), matching the Nomad Variables specification.
  - [ ] Clarify in hover text and documentation that `nomad-variable` is the `nomad var put -f`
        format, not the job `-var-file` format.
  - [ ] Add tests for missing `items` (diagnostic) and present `items` (clean).
- **Acceptance:** a variable spec without `items` reports a required-block diagnostic; a valid
  `path`/`namespace`/`items` file is clean.

### Phase 6 — Documentation and release (REL)

#### REL-01 — Documentation update
- **Priority:** P1 · **Size:** S · **Depends:** SPEC/VAL tasks
- **Files:** `README.md`, `FEATURES.md`, `docs/compatibility.md` (new)
- **Work**
  - [ ] Rewrite `FEATURES.md` from the actual implemented state, with a "Nomad spec version"
        column.
  - [ ] Add a compatibility matrix: `nomad-ls` version -> Nomad spec version -> known gaps.
  - [ ] Document the file-kind matrix: language ID, suffix, Nomad command, and which kinds are not
        supported (JSON job, `-var-file`, etc.).
  - [ ] Document settings, supported LSP methods, and limitations (single-file scope until WS-02,
        no cluster validation, no third-party driver schemas).
  - [ ] Add a short "how to update the spec" section pointing at FND-02.
- **Acceptance:** docs match code; the matrix is part of the release checklist.

#### REL-02 — License, changelog, and contribution process
- **Priority:** P2 · **Size:** S · **Depends:** —
- **Files:** `LICENSE` (new), `CHANGELOG.md` (new), `CONTRIBUTING.md` (new)
- **Work**
  - [ ] Choose and add a license (confirm with the maintainer; if upstream code is reused, keep its
        notices).
  - [ ] Add a changelog with the spec-parity entries.
  - [ ] Document the spec-update workflow (regenerate manifest, run conformance, update docs).
- **Acceptance:** files exist and are referenced from README.

#### REL-03 — Release milestones
- **Priority:** P2 · **Size:** S · **Depends:** REL-01/02
- **Work**
  - [ ] Cut `v0.1.0` after M2 with release notes focused on spec parity.
  - [ ] Cut subsequent minor versions after M3, M4, M5.
  - [ ] Verify the release archives include the new binary and docs.
- **Acceptance:** release notes state the exact Nomad spec version; archives install and start.

---

## 8. Verification strategy

- **Unit tests:** one positive and one negative fixture per schema body and validator.
- **Conformance test:** generated manifest + allowlist (FND-03); fails on drift and on stale
  allowlist entries.
- **Corpus test:** real Nomad v2.1.1 jobs (FND-04); fails on false positives.
- **Protocol tests:** in-process LSP client (LSP-13); capabilities and end-to-end flows.
- **Race tests:** `go test -race ./...` in CI.
- **Manual editor smoke test:** Zed and VS Code extensions, plus a minimal Neovim `vim.lsp.start`
  config; verify open/change/complete/hover/format/symbols.
- **Cross-platform:** CI on Linux, macOS, and Windows; the named-pipe transport needs a Windows
  test.

Suggested commands:

```sh
make
go test ./...
go test -race ./...
go vet ./...
go run ./tools/specgen -nomad-dir /path/to/nomad -tag v2.1.1
```

---

## 9. Risks and decisions

1. **Dual-form `env`/`meta`.** Nomad accepts both `env { ... }` and `env = { ... }` in some bodies.
   `hcl-lang` has no built-in "attribute or block with the same name" schema. **Decision needed:**
   support both by extending the schema/validator, or document the attribute form as unsupported.
   Recommendation: test whether two map entries with the same name work in `hcl-lang`; if not, add a
   narrowly scoped validator exception and keep the block form as canonical.
2. **Spec pin policy.** Pin one stable version per release (current: 2.1.1). A scheduled job or a
   manual step regenerates the manifest when a new Nomad minor is released. Do not chase `main`.
3. **Undocumented API fields.** `network.device/cidr/ip`, `check.advertise/notes`,
   `identity.service_name`, and `service.check_restart` are in the API structs but not in current
   docs. Verify each with a `jobspec2` parse probe; add with an "undocumented" note only if Nomad
   accepts them.
4. **Deprecated fields.** Model them as deprecated (not absent) so existing jobs stay clean and get
   a warning with a replacement. Remove only fields that current Nomad rejects (`vault_token`,
   `consul_token`).
5. **Code actions need diagnostic codes.** `hcl-lang` returns plain `hcl.Diagnostics`. Add stable
   codes in `internal/hcl2lsp` or in custom validators before implementing LSP-09.
6. **JSON jobspec effort.** `hcl-lang`'s JSON support exists and its tests cover references, but a
   JSON body schema with blocks/labels needs validation. Prototype early in WS-04; if it is too
   costly, ship it after the editor features.
7. **Fork maintenance.** The decoder is pinned to `loczek/hcl-lang`. Features used by LSP-03..07 are
   already present. If a capability needs a fork change, upstream it or vendor the patch and track
   the pin.
8. **Over-scope.** Spec parity (M0-M2) is the contract; LSP features and other kinds are separate
   releases. Do not block v0.1.0 on editor features.
9. **Corpus licensing.** Nomad is MPL-2.0. Vendored job files need attribution; prefer files from
   `command/asset` and docs with clear provenance.
10. **Type validation false positives.** Expressions cannot always be evaluated statically. Skip
    validation when `Value()` returns diagnostics or an unknown/dynamic value; never report a type
    error for `var.*`, `local.*`, or function calls.

---

## 10. Sources and method

Reference sources for Nomad v2.1.1:

- Release: <https://github.com/hashicorp/nomad/releases/tag/v2.1.1>
- Job/task structs and HCL tags: `api/jobs.go`, `api/tasks.go`, `api/services.go`,
  `api/resources.go`, `api/consul.go`, `api/scaling.go`, `api/node_pools.go`,
  `api/batch_job_queue.go`, `api/quota.go`, `api/volume.go` (as applicable)
- HCL conversions and dual-form handling: `jobspec2/hcl_conversions.go`,
  `jobspec2/types.config.go`, `jobspec2/hclutil/*`
- Node pool batch queue: `api/batch_job_queue.go`
- Job specification docs: <https://developer.hashicorp.com/nomad/docs/job-specification>

The comparison used a sparse checkout of `hashicorp/nomad` at tag `v2.1.1`:

```sh
git clone --depth 1 --branch v2.1.1 --filter=blob:none --sparse \
  https://github.com/hashicorp/nomad.git nomad
cd nomad
git sparse-checkout set api jobspec2 command/agent
```

The `hcl:"..."` tags in the `api` package were extracted and compared with the LSP schema; the
`jobspec2` conversion code was checked for fields that are rewritten or dual-form. The LSP baseline
was built and tested with Go 1.27.3. The `hcl-lang` fork at commit `3b1ce0b53147` was inspected to
confirm which decoder APIs are already available.

---

## Appendix A — Task index

| ID | Task | Phase | Priority | Size | Depends |
|---|---|---|---|---|---|
| FND-01 | Pin the reference Nomad version | 0 | P0 | S | — |
| FND-02 | Generate and check in a spec manifest | 0 | P0 | M | FND-01 |
| FND-03 | Conformance test: schema vs manifest | 0 | P0 | M | FND-02 |
| FND-04 | Real-job corpus test | 0 | P0 | M | FND-03 |
| FND-05 | CI: tests, vet, race, build | 0 | P0 | S | FND-08 |
| FND-06 | Fix diagnostics/completion conversion | 0 | P0 | S | — |
| FND-07 | Store and document-state safety | 0 | P0 | S | — |
| FND-08 | Repair the baseline test suite | 0 | P0 | S | — |
| SPEC-01 | Group: max_run_duration + deprecated fields | 1 | P1 | S | FND-03 |
| SPEC-02 | Resources: secrets/disk/iops/network | 1 | P1 | S | FND-03 |
| SPEC-03 | Network: shape and enums | 1 | P1 | S | FND-03 |
| SPEC-04 | Constraint: operators and shorthands | 1 | P1 | S | FND-03 |
| SPEC-05 | Service and check gaps/enums | 1 | P1 | M | FND-03 |
| SPEC-06 | Identity: extra_claims/service_name | 1 | P1 | S | FND-03 |
| SPEC-07 | Logs and change_script | 1 | P1 | S | FND-03 |
| SPEC-08 | Migrate/vault/template | 1 | P1 | S | FND-03 |
| SPEC-09 | Job/UI/artifact/multiregion/periodic/scaling | 1 | P1 | M | FND-03 |
| SPEC-10 | Map-typed blocks as blocks | 1 | P1 | L | FND-03 |
| SPEC-11 | Dynamic blocks in every body | 1 | P1 | S | FND-03 |
| SPEC-12 | Enums: core job/group/task | 1 | P1 | M | SPEC-01..11 |
| SPEC-13 | Enums: service/check/connect/gateway | 1 | P1 | M | SPEC-05 |
| SPEC-14 | Docs, hover, links | 1 | P1 | M | SPEC-01..13 |
| SPEC-15 | Job-level task + variable refinements | 1 | P2 | S | SPEC-01 |
| SPEC-16 | Per-body schema tests | 1 | P1 | M | SPEC-01..14 |
| VAL-01 | Attribute type validation | 2 | P1 | M | FND-03, SPEC-09 |
| VAL-02 | Allowed-value validation | 2 | P2 | S | VAL-01, SPEC-12/13 |
| VAL-03 | Cross-field/semantic rules | 2 | P2 | L | VAL-01 |
| VAL-04 | Deprecation/unknown-driver warnings | 2 | P2 | S | SPEC-07/08 |
| VAL-05 | Diagnostics transport quality | 2 | P1 | M | FND-06 |
| VAL-06 | Reference/variable validation | 2 | P2 | M | VAL-05 |
| VAL-07 | Validation fixtures | 2 | P2 | M | VAL-01..06 |
| LSP-01 | Lifecycle/capabilities/encoding/sync | 3 | P2 | L | FND-07 |
| LSP-02 | Completion quality | 3 | P1 | M | FND-06, SPEC-12/13 |
| LSP-03 | Document symbols | 3 | P2 | S | LSP-01 |
| LSP-04 | Folding ranges | 3 | P2 | S | LSP-01 |
| LSP-05 | Semantic tokens | 3 | P3 | M | LSP-01 |
| LSP-06 | Document links and code lenses | 3 | P3 | S | LSP-01 |
| LSP-07 | Definition and references | 3 | P2 | M | LSP-01, VAL-06 |
| LSP-08 | Rename and prepare rename | 3 | P3 | M | LSP-07 |
| LSP-09 | Code actions and quick fixes | 3 | P2 | L | VAL-05, LSP-07 |
| LSP-10 | Pull diagnostics | 3 | P3 | M | VAL-05 |
| LSP-11 | Range/on-type formatting | 3 | P3 | M | LSP-01 |
| LSP-12 | Inlay hints and selection ranges (optional) | 3 | P4 | M | LSP-01 |
| LSP-13 | Protocol test harness | 3 | P1 | M | FND-05 |
| WS-01 | Language/file-kind detection | 4 | P2 | S | LSP-01 |
| WS-02 | Workspace index and variable files | 4 | P3 | L | WS-01 |
| WS-03 | Settings and didChangeConfiguration | 4 | P2 | M | LSP-01 |
| WS-04 | JSON jobspec parsing/schema | 4 | P3 | L | WS-01, LSP-01 |
| WS-05 | JSON features and formatting | 4 | P3 | M | WS-04 |
| WS-06 | Performance and benchmarks | 4 | P4 | M | WS-02 |
| KIND-01 | Node pool: scheduler_config + batch_queue | 5 | P2 | M | FND-03 |
| KIND-02 | Resource quota parity | 5 | P3 | M | FND-03 |
| KIND-03 | Agent configuration parity | 5 | P3 | L | FND-02 |
| KIND-04 | Namespace spec audit | 5 | P4 | S | FND-02 |
| KIND-05 | Cross-kind corpus tests | 5 | P4 | S | KIND-01..04, KIND-06..09 |
| KIND-06 | Job variable files (`-var-file`) | 5 | P3 | M | WS-01 |
| KIND-07 | Volume kinds and create/register semantics | 5 | P2 | M | FND-03, KIND-05 |
| KIND-08 | ACL policy schema corrections | 5 | P2 | M | FND-03 |
| KIND-09 | Nomad Variables spec: required items | 5 | P3 | S | FND-03 |
| REL-01 | Documentation update | 6 | P1 | S | SPEC/VAL |
| REL-02 | License, changelog, contribution process | 6 | P2 | S | — |
| REL-03 | Release milestones | 6 | P2 | S | REL-01/02 |

**Minimum path for "full job spec":** FND-01..08, SPEC-01..16, VAL-01..03, VAL-05, WS-01,
KIND-06, REL-01, then `v0.1.0`. File-kind detection and `-var-file` support are included because
they determine whether a job file is even recognized as a job.

**Fast first PR (one afternoon):** FND-08, SPEC-01, SPEC-02, SPEC-07, SPEC-08, SPEC-09, plus
the `node-pool` `scheduler_config` fix. These are the one-line/large-impact corrections identified in
section 4.1.
