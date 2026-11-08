# Contributing

Thanks for taking the time to contribute.

## Prerequisites

- Go 1.26.2 or newer (the module declares `go 1.26.2`; see `go.mod`)
- `make` for the makefile targets
- Optional: a checkout of the Nomad release pinned in `internal/nomad/version.go`, needed
  only when you regenerate the spec manifest

## Development setup

```shell
$ make build      # build ./bin/nomad-ls
$ go install      # install the binary into $GOBIN
$ make dev        # rebuild on file changes (requires watchexec)
```

To try a local build in Zed, run `go install` and then `editor: restart language server`
from the command palette. The Zed extension definition lives in `zed-nomad-extension`.

## Checks before a pull request

Run every check the CI runs. All of them must pass:

```shell
$ make vet
$ make build
$ make test
$ make test-race
```

A failing test, `go vet` diagnostic, or build error blocks the merge. Do not skip a test or
delete it without a replacement; if a test cannot run in an environment, make it skip
explicitly with a comment that explains why.

## Layout

| Path | Contents |
| --- | --- |
| `internal/nomad/version.go` | The pinned Nomad release (the single source of truth) |
| `internal/schema/**` | Hand-written `hcl-lang` schemas for every document kind |
| `internal/schema/testdata/nomad_v2.1.1.json` | Generated manifest of the Nomad `api` package |
| `internal/schema/testdata/known_gaps.json` | Allowlist of accepted schema/spec differences |
| `internal/schema/testdata/corpus/` | Real, invalid, and no-false-positive job fixtures |
| `internal/schema/conformance/` | Schema-vs-manifest conformance test |
| `internal/schema/corpus_test.go` | Corpus validation test |
| `internal/validators/` | Static validators (types, enums, cross-field rules, deprecations) |
| `internal/hcl2lsp/`, `internal/lsp/` | LSP conversion and request handlers |
| `tools/specgen/` | Manifest generator |

## Working on a schema field

1. Find the field in the manifest (`internal/schema/testdata/nomad_v2.1.1.json`) and note its
   `kind` (`attr` or `block`), Go type, and optional/required/label flags.
2. Change the schema in `internal/schema/**`. Add a description and a documentation link.
3. Add or update the test in the matching `*_test.go`: a valid snippet must produce no
   diagnostics and an invalid snippet must produce the expected summary.
4. Run `go test ./internal/schema/... ./internal/schema/conformance/...` and
   `go test ./internal/validators/...`.
5. If the schema and the manifest cannot agree yet, add an entry to
   `internal/schema/testdata/known_gaps.json`. Every entry needs a `reason` and a `task`
   ID. Remove the entry in the change that fixes the gap; the test fails on stale entries.

Never change a schema field to make a fixture pass. Fix the fixture or the schema so both
match the pinned Nomad release.

## Updating the pinned Nomad specification

The pin lives in `internal/nomad/version.go` and is duplicated nowhere else in code. The
manifest, the conformance allowlist, and the documentation tables all derive from it.

1. **Check out the Nomad release.** Use a shallow sparse checkout so only the packages that
   carry the specification are fetched:

   ```shell
   $ git clone --depth 1 --branch v2.1.1 --filter=blob:none --sparse \
       https://github.com/hashicorp/nomad.git /tmp/nomad
   $ cd /tmp/nomad
   $ git sparse-checkout set api jobspec2 command/agent
   ```

2. **Bump the pin.** Update `SpecVersion`, `SpecDate`, `SpecTag`, and `SpecCommit` in
   `internal/nomad/version.go`.

3. **Regenerate the manifest.** The generator reads the `hcl:"..."` tags of the `api`
   package and writes `internal/schema/testdata/nomad_v<version>.json` (the default `-out`
   includes the pinned version, so a new pin writes a new file; delete the old one):

   ```shell
   $ go run ./tools/specgen -nomad-dir /tmp/nomad
   ```

   Regenerating twice from the same checkout must produce a byte-identical file. If it does
   not, the generator has a bug; fix the generator before committing the manifest.

4. **Run the conformance test.**

   ```shell
   $ go test ./internal/schema/conformance/...
   ```

   Each failure is either a schema field to fix or a deliberate difference. For a deliberate
   difference, add a `known_gaps.json` entry with the gap kind, a reason, and the task that
   will close it. Keep the allowlist small and delete entries as the gaps are closed.

5. **Refresh the corpus.** If the new release adds job features, add an authored fixture
   under `internal/schema/testdata/corpus/authored/`. Vendor upstream files only when they
   are MPL-2.0 or compatibly licensed: files under Nomad's `command/` and `e2e/`
   directories are BUSL-1.1 and must not be copied. Every vendored file goes into `NOTICE`
   with its upstream path, tag, and commit. Then run:

   ```shell
   $ go test ./internal/schema/...
   ```

6. **Update the documentation.** Change the version in the tables in `README.md`,
   `FEATURES.md`, and `docs/compatibility.md`, and record the change under `CHANGELOG.md`.
   The compatibility matrix is part of the release checklist; see `docs/releasing.md`.

7. **Run the full check set** from the section above, then commit the pin, the manifest, the
   schema changes, the allowlist, the fixtures, and the docs together with:

   ```
   feat(spec): pin Nomad vX.Y.Z
   ```

## Third-party material

Only add files whose license permits redistribution in this repository. Vendored job
fixtures keep their SPDX header, and each one is listed in `NOTICE` under its upstream path
and commit. This repository grants no license of its own; the vendored fixtures remain under
their upstream license (MPL-2.0), which `NOTICE` records.

## Releases

Release versions, the milestone table, and the checklist live in
[`docs/releasing.md`](docs/releasing.md). Tags are cut from `main`, never from a feature
branch. The tag triggers `.github/workflows/build.yaml`, which builds the archives, includes the
binary and the documentation, and opens a draft GitHub release. Release notes live in
`docs/releases/` and must state the exact Nomad spec version.

## Commits and pull requests

- Use [Conventional Commits](https://www.conventionalcommits.org/) with an imperative
  subject line: `feat(schema): ...`, `fix(validation): ...`, `docs: ...`, `test: ...`,
  `ci: ...`, `build: ...`, `refactor: ...`, `chore: ...`.
- Use a scope that names the package or area, for example `schema`, `validators`, `lsp`,
  `hcl2lsp`, `specgen`, `store`.
- Keep one logical change per commit so the history stays reviewable.
- Add tests in the same commit as the behavior they cover.
- Describe the user-visible effect in the commit body when the subject alone is not enough.
