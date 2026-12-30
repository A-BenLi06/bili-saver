# CI and releases

GitHub Actions validates every branch push and pull request. The same CI workflow
runs again against each release tag before any assets or images are published.
Version policy and the development loop are defined in
[CONTRIBUTING.md](../CONTRIBUTING.md); this page describes the workflow wiring.

## Continuous integration

`CI` calls `python scripts/check.py` on Linux and Windows; Linux adds `--race`.
The shared gate checks formatting without rewriting, builds, runs `go vet`, Go
tests, Python tooling regressions and diff whitespace checks. CI additionally
verifies module checksums. Both
systems build, extract, and execute a release archive. A separate container job
builds the core image and checks its version and ffmpeg. Fork pull requests use
read-only permissions and do not receive publishing credentials.

The Go toolchain is read from `go.mod`. Build and test commands explicitly target
`./internal/...` and `./cmd/...`, avoiding runtime data and scratch directories.
Dependencies use `https://goproxy.cn,direct`, matching the project's development
environment. The optional teriteri frontend is not part of these core releases;
its existing Docker Compose source build remains available.

## Publishing a version

Completed changes are committed independently of releases. Keep their notes in
[CHANGELOG.md](../CHANGELOG.md) under Unreleased. When a release is authorized,
prepare dated release/migration notes, pass the gate and use a clean checkout.
Push the reviewed commit before creating and pushing an annotated version tag,
for example from PowerShell:

```powershell
git tag -a v0.2.0 -m 'Release 0.2.0'
git push origin v0.2.0
```

Use `vMAJOR.MINOR.PATCH` for stable releases. Preview channels are restricted to
lowercase `alpha.N`, `beta.N` and `rc.N`, such as `v0.2.0-rc.1`; N starts at 1.
Other channels, missing prefixes, leading-zero numeric identifiers and `+build`
metadata are rejected by the shared parser before publishing. The prefixed tag
must fit OCI's 128-character limit. Internal archive smokes retain `0.0.0-ci`
through the existing `--version` packaging interface; it is not an official tag.

Git tags are the official product version source, separate from schema, export
and plugin versions. Never move or reuse a published version; use a new version
for a correction. Tags select the exact source revision; the workflow never
creates or moves them.

After validation, the workflow builds six CGO-free archives:

| Operating system | Architectures | Format |
| --- | --- | --- |
| Linux | amd64, arm64 | `.tar.gz` |
| macOS (`darwin`) | amd64, arm64 | `.tar.gz` |
| Windows | amd64, arm64 | `.zip` |

Each archive contains the executable, `config.example.yaml`, and `README.md`.
The injected CLI version matches the tag without `v`. Install ffmpeg separately
for binary installations. A single `checksums.txt` covers all six archives and the pinned core-only `compose.yaml`.
The container initializes a missing `/data/config.yaml` only for `serve`. The default
archive and credentials live under `/data/data/`. Keep the whole bind mount on upgrade.
Test the published image with a signed-out pull on both target architectures.
The source-build Compose file in `deploy/` is separate and includes the optional web service.

The core container is published to `ghcr.io/<owner>/<repository>:<tag>` for
`linux/amd64` and `linux/arm64`, with ffmpeg included. Repository names are
lowercased automatically. Stable releases also update `:latest`; prereleases
leave it untouched. Stable tags should be published in ascending version order
because each successful stable run updates `:latest` and the latest Release.

The GitHub Release is published after the image succeeds. Assets are uploaded
to a draft before the Release becomes visible. The metadata, image and asset
jobs each check for an already published release; rerunning cached successful
jobs cannot bypass that check. Asset replacement with `--clobber` is allowed
only while the release is a draft. Published releases are refused before image
or asset writes, including previews. Permission, rate-limit, transport and
malformed-response failures stop publishing rather than assuming absence.
After a by-tag 404, the guard also verifies release-list read access, so a
private repository permission failure cannot masquerade as a missing release.

Failed runs with an unpublished draft can be retried from the Actions page.
Publishing to GHCR and GitHub Releases is not atomic: a late failure can leave
an image and a draft Release. Inspect that state before retrying. These checks
protect workflow retries; they do not lock out manual publication from another
process or enable repository-side immutable releases automatically.

## Repository settings

- Enable GitHub Actions and allow the SHA-pinned actions in these workflows.
- Publishing uses the automatic `GITHUB_TOKEN`: only the image job requests
  `packages: write`, and only the release job requests `contents: write`.
  No personal access token or Docker Hub credentials are required.
- If the GHCR package already exists, grant this repository Actions write access
  in the package settings. For anonymous image pulls, set package visibility to
  public after its first publication; repository visibility alone is insufficient.
- To require CI before merging, add `Go (ubuntu-latest)`, `Go (windows-latest)`,
  and `Container smoke test` as required checks in the branch ruleset after their
  first run. Workflow files do not change repository protection settings.

Third-party actions are pinned to commit SHAs. Dependabot checks GitHub Actions
weekly and groups update pull requests.

## Local verification

With Go from `go.mod` and Python 3.9 or newer in PATH:

```powershell
$env:GOPROXY = 'https://goproxy.cn,direct'
python scripts/check.py
python scripts/check.py --race  # Optional locally unless concurrency is affected.
python scripts/release.py --version 0.2.0-rc.1 --os windows --arch amd64
```

Archives are written to ignored `dist/`. Other targets use the same script with
`--os linux|darwin|windows` and `--arch amd64|arm64`; `--output` can place archives
under Temp. Local packaging does not publish or require a version tag. Without
linker injection, the CLI displays a development version using Go's embedded
Git revision and dirty state, falling back to `0.0.0-dev` without VCS metadata.
Explicit injected versions preserve the existing output and archive names.

The readonly publication guard can also be run separately when a GitHub token
with contents read permission is available in `GH_TOKEN` or `GITHUB_TOKEN`:

```powershell
python scripts/release.py --check-publish v0.2.0 --repository owner/repository
```

It uses the [GitHub release-by-tag API](https://docs.github.com/en/rest/releases/releases#get-a-release-by-tag-name).
Build the core image with:

```powershell
$goVersion = (Get-Content go.mod | Where-Object { $_ -match '^go ' }).Split(' ')[1]
docker build --build-arg "GO_VERSION=$goVersion" --build-arg VERSION=0.2.0-rc.1 -f deploy/Dockerfile -t bili-saver:local .
docker run --rm bili-saver:local version
```

The Docker build context permits only `go.mod`, `go.sum`, `cmd/`, and `internal/`.
Local configuration, cookies, databases, media, Git metadata, and scratch files
are excluded. These workflows publish release artifacts; they do not deploy or
restart an application server.

References: [GitHub Go workflows](https://docs.github.com/en/actions/tutorials/build-and-test-code/go)
and [Docker multi-platform builds](https://docs.docker.com/build/ci/github-actions/multi-platform/).
