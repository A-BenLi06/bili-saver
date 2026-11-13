# Contributing to bili-saver

This is the development and release policy for people and agents. Read
[AGENTS.md](AGENTS.md) for product invariants, [ARCHITECTURE.md](ARCHITECTURE.md)
for implementation boundaries and [COORDINATION.md](COORDINATION.md) for shared
file ownership. Current user instructions take precedence over repository
defaults. Historical handoff notes describe past practice, not current policy.

## Development loop

1. Inspect `git status` and the current [claims](CLAIMS.md). Preserve unrelated
   work. Register the scope before a substantial change; reread shared code
   immediately before editing it.
2. Implement one coherent change, with tests for meaningful behavior or failure
   boundaries. Use temporary archives, ports and output binaries for validation.
3. Run the verification gate below. Inspect the diff and stage only the intended
   files. A partially verified change remains `wip` until the full gate passes.
4. Record what changed, why and the actual verification in root `walkthrough.md`.
   Generate an ISO 8601 timestamp including its UTC offset, for example in
   PowerShell 7:

   ```powershell
   [DateTimeOffset]::UtcNow.ToOffset([TimeSpan]::FromHours(8)).ToString('yyyy-MM-ddTHH:mm:sszzz')
   ```

5. Commit each completed, verified unit. Mark the claim done and leave the
   required handoff. Publishing and deployment are separate from committing.

Do not run a repository-wide cleanup, stage someone else's files or restart
production as part of routine verification. A smoke service must have its own
archive/configuration and be stopped by its recorded process ID. Keep runnable
builds outside the repository root, using an explicit `-o` destination.

## Verification gate

Use the Go version declared in `go.mod`, Python 3.9+ and Git. Windows development
uses PowerShell 7. Put the user-installed Go toolchain in PATH if necessary;
prefer the configured proxy, with `https://goproxy.cn,direct` as the project
fallback. Dependencies are readonly during verification.

```powershell
python scripts/check.py
python scripts/check.py --race  # Also requires a C compiler.
```

The script checks formatting without rewriting files, builds and vets maintained
Go packages, runs their tests and the Python tooling regressions, and checks
whitespace in both staged and unstaged diffs. The build disables CGO; race mode
enables it for the race suite.
It preserves a configured Go proxy and otherwise uses the project fallback.
On Windows it can find Go in the standard user installation under
`%USERPROFILE%/.local/go/bin` when it is absent from PATH. CI calls this same
entrypoint on Linux and Windows; module verification and packaging smokes are
additional CI checks. Format intended edits separately before rerunning it.

Changes to concurrent behavior also require the relevant race tests. Linux CI
runs the full gate with `--race`. API/UI changes require an isolated behavioral smoke;
recovery changes require restart/failure evidence. These additional checks
supplement the gate. The maintained Go source roots are `internal` and `cmd`;
the root `./...` pattern can traverse runtime data and scratch trees.

## Versions and release names

The Git tag is the source of truth for an official release. There is no second
manually synchronized product version file. Commit completion does not imply a
new product version; collect pending changes under `Unreleased` in
[CHANGELOG.md](CHANGELOG.md).

| Kind | Form | Example |
| --- | --- | --- |
| Stable tag | `vMAJOR.MINOR.PATCH` | `v0.2.0` |
| Preview tag | `vMAJOR.MINOR.PATCH-channel.N` | `v0.2.0-rc.1` |
| Binary release version | Tag without `v` | `0.2.0-rc.1` |
| Development build | `0.0.0-dev+g<12-character revision>[.dirty]` | `0.0.0-dev+g012345abcdef.dirty` |
| Build without VCS information | `0.0.0-dev` | Source archive or unstamped build |
| Internal packaging smoke | `0.0.0-ci` | Never an official release tag |
| Distribution archive | Existing product/version/OS/architecture format | `bili-saver_0.2.0_windows_amd64.zip` |

Release channels are lowercase `alpha`, `beta` and `rc`. Preview counters start
at 1 and reset for a new channel or target release. Numeric components have no
leading zeroes. Official tags and distributable versions exclude `+metadata`
because they are also used as OCI image tags; development display metadata is
not an image publication tag.

Use PATCH for compatible fixes and MINOR for compatible features. During `0.x`
development, incompatible changes also increment MINOR and require explicit
migration/compatibility notes. After declaring a stable `1.x` contract,
incompatible changes increment MAJOR. Reset lower components after incrementing
a higher one. See [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

Product versions, schema migration integers, export-format versions and plugin
versions evolve independently. A schema change does not automatically imply a
product MAJOR change; classify its actual compatibility impact. Migration
checksums and existing origin identities remain immutable.

## Release procedure

1. Select the next version from the changes' compatibility impact. Move the
   relevant `Unreleased` notes to a dated release heading and retain a fresh
   `Unreleased` section. Include upgrade instructions when needed.
2. Pass the full gate on the intended source, review the diff and commit the
   release notes. Release from a clean checkout of that commit.
3. Create an annotated tag only as a separately authorized release operation.
   Never move/reuse a version tag or repair a published version in place; issue
   a new version. Do not fabricate historical tags from old version literals.
4. Pushing the tag runs validation, builds six archives and publishes the image
   and GitHub Release. Before external writes, publishing must reject an
   already published release; draft retries remain allowed. Previews do not
   update `latest`. Publish stable versions in ascending order.

Release packaging and deployment are separate. The workflow does not restart
the service. Docker/GitHub publication is not one transaction: a failed release
can leave an image and draft, which must be inspected before retry. Operational
details are in [CI and releases](docs/ci-cd.md).

## New code and Git naming

These rules apply to new names. Existing identifiers, filenames, serialized
keys and archive paths are retained, including when referenced by new code.
There is no bulk rename or new historical naming-lint requirement.

- Write new identifiers and developer documentation in English. Use Go's
  exported/unexported casing and consistent initialisms such as `ID`, `HTTP`,
  `URL`, `JSON`, `BVID` and `CID`; a standalone local can be `bvid`. Follow
  [Go review guidance](https://go.dev/wiki/CodeReviewComments#initialisms).
- New Go filenames use lowercase words separated by underscores, with the
  standard `_test.go` and platform suffixes. Ordinary document filenames use
  lowercase words separated by hyphens; established root entrypoints keep their
  conventional names.
- New project-owned JSON/YAML/SQL names use lowercase underscores. Declare
  serialization tags explicitly; preserve third-party wire contracts exactly.
  Avoid importing development policy into product UI or configuration fields.
- New commits use `type(scope): imperative English summary`; scope is optional.
  Types are `feat`, `fix`, `perf`, `refactor`, `test`, `docs`, `build`, `ci`,
  `chore` and `revert`. Describe the resulting change, not conversation history.
- Use short task branches such as `feat/collection-audit`, `fix/media-boundary`,
  `docs/release-policy` or `chore/tooling`. Automated `codex/` and `dependabot/`
  branches are allowed. Keep existing branches and history intact.

## Documentation ownership

This file defines the development policy. AGENTS is the agent quick reference;
COORDINATION defines ownership/handoff mechanics; ARCHITECTURE describes the
current design; the changelog summarizes changes for a release; root walkthrough
records completed work and measured evidence. Link these sources instead of
copying changing version numbers, package counts or commands into many places.
