# Releasing

Releases follow [Semantic Versioning](https://semver.org/spec/v2.0.0.html). Before `v1.0.0`,
minor versions mark milestones and may add features; patch versions fix defects.

## Milestones

| Version | Ships after | Theme | Release notes |
| --- | --- | --- | --- |
| `v0.1.0` | M2 (job-spec parity and validation) | Nomad 2.1 job-spec parity: no false positives, real diagnostics | [`releases/v0.1.0.md`](releases/v0.1.0.md) |
| `v0.3.0` | M3 (editor surface) | Document symbols, folding, semantic tokens, links, references, rename, code actions, pull diagnostics | written at cut time |
| `v0.4.0` | M4 (workspace and JSON) | Extension-aware file kinds, workspace index, variable files, settings, JSON jobspec | written at cut time |
| `v0.5.0` / `v1.0.0` | M5 (other kinds) and M6 | Agent, node pool, quota, volumes, namespace parity; documentation complete | written at cut time |

A release may be cut early (for example a `v0.1.1` patch for a schema regression) without
moving to the next milestone. Skip a milestone only when its theme is dropped; record the
decision in `CHANGELOG.md`.

## Checklist

Run the checklist in order. Do not tag a release while a step is incomplete.

1. **Confirm the pin.** Read `internal/nomad/version.go` and note `SpecVersion` and
   `SpecDate`. This is the Nomad specification version the release models.
2. **Confirm the checks are green** on the commit to tag:

   ```shell
   $ make vet
   $ make build
   $ make test
   $ make test-race
   ```

   The CI workflow must also be green on Linux, macOS, and Windows.
3. **Update the changelog.** In `CHANGELOG.md`, move the `Unreleased` entries under a new
   `## [x.y.z] - YYYY-MM-DD` heading. The section must name the Nomad spec version.
4. **Update the version tables** in `README.md`, `FEATURES.md`, and
   `docs/compatibility.md`: add a row for the new version and mark the previous row as
   superseded. Confirm the pinned specification in every table matches
   `internal/nomad/version.go`.
5. **Write the release notes** in `docs/releases/vX.Y.Z.md` if the milestone does not already
   have a file. The notes must state:
   - the exact Nomad spec version and release date,
   - the user-visible changes, grouped like the changelog,
   - upgrade notes for schema and diagnostic changes,
   - a link to the compatibility matrix for known gaps.
6. **Commit** the changelog, the tables, and the notes:

   ```
   docs(release): prepare vX.Y.Z
   ```

7. **Tag and push.**

   ```shell
   $ git tag -s vX.Y.Z -m "vX.Y.Z (Nomad spec X.Y.Z)"
   $ git push origin vX.Y.Z
   ```

   The tag triggers `.github/workflows/build.yaml`, which builds every target and creates a
   draft GitHub release. Tags are cut from `main` only, never from a feature branch.
8. **Verify the draft release.** For every platform archive:
   - the archive contains the `nomad-ls` binary (or `nomad-ls.exe`) at its root,
   - the archive contains `README.md`, `LICENSE`, `NOTICE`, `CHANGELOG.md`, `FEATURES.md`,
     and the `docs/` directory,
   - the binary starts and answers an LSP `initialize` request.

   Verify a local build with the same steps:

   ```shell
   $ GOOS=linux GOARCH=amd64 go build -o /tmp/rel/nomad-ls .
   $ cd /tmp/rel && tar -czf nomad-ls_linux_amd64.tar.gz *
   $ tar -tzf nomad-ls_linux_amd64.tar.gz
   ```

   To check that the binary starts, run `nomad-ls --stdio` and send an `initialize` request
   with `Content-Length` framing; the response must contain `"name":"nomad-ls"`. An invalid
   flag must print the usage text and exit non-zero.
9. **Publish the draft release.** Copy `docs/releases/vX.Y.Z.md` into the release body. The
   release notes must state the exact Nomad spec version.
10. **Check the artifacts after publishing.** Download one archive, unpack it, and repeat the
    startup check from step 8.

## Post-release

- Open a follow-up task if the pin is behind the latest Nomad minor release.
- Keep `CHANGELOG.md`'s `Unreleased` section as the only place for new entries.
