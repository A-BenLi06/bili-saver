# Walkthrough

## 2026-12-19T13:04:36+08:00 — Avatar saving scope

Added collector.avatar_scope to the collection settings and configuration API.
The default all preserves existing behavior. Uploaders-only and none avoid
enumerating comment avatars, and card generation follows the same policy.
Covers, original metadata and previously saved files remain intact.

Verified all three modes with a local image server, card request suppression,
PATCH validation and persisted settings. The shared build initially encountered
unfinished storage routes and helpers. Python scripts/check.py and JavaScript
syntax checks passed in a temporary clone containing only this change.

## 2026-11-12T14:47:19+08:00 — Configure CI/CD

The requested delivery scope is GitHub Releases and GHCR images, without server
deployment. Existing application changes in the working tree remain independent.

Changes and rationale:

- Added reusable GitHub Actions CI for branch pushes, pull requests, manual runs,
  and release validation. It checks gofmt, module integrity, build, vet, and all
  internal tests on Linux/Windows, with Linux race detection and native archive
  execution. Container CI checks the CLI version and bundled ffmpeg.
- Read the Go version from go.mod, use the project's Go proxy, and target maintained
  cmd/internal packages so local data and scratch trees are not scanned.
- Added strict version-tag releases: six CGO-free Linux/macOS/Windows amd64/arm64
  archives, SHA-256 checksums, and a linux/amd64 + linux/arm64 GHCR core image.
  Prereleases do not move latest. A draft Release is published after the image
  succeeds, and failed publishing runs can be retried for the same tag.
- Added standard-library Python packaging with an injected CLI version, public
  config example and README, including explicit Unix executable permissions even
  when packaging from Windows.
- Updated the core Dockerfile for native cross-compilation, a supplied Go version,
  readonly modules and injected release versions. Added a source-only Docker
  context allowlist to exclude local credentials, archive data and scratch files.
- Pinned Actions to verified upstream commit SHAs and added weekly Dependabot
  updates. Documented release commands, GHCR settings, required-check setup,
  local verification, and the fact that image/Release publication is not atomic.

Validation:

- actionlint v1.7.12 passed both workflows; all 12 embedded shell scripts passed
  bash syntax checks. YAML and Python syntax checks passed.
- Executed the actual release metadata code for stable/prerelease tags, lowercase
  registry names, latest isolation, and invalid version rejection.
- Current worktree: build/vet and all internal tests passed on Windows. gofmt
  reported no changes. Final native archive extraction/execution used the actual
  workflow Python code and returned `bili-saver 0.0.0-ci`.
- Isolated clean HEAD plus CI/CD files: module verification, build, vet and all
  internal tests passed. Built all six release archives; verified PE/ELF/Mach-O
  architecture headers, archive contents, Unix executable permissions and SHA-256.
- An additional cross-build of the unrelated pending gopsutil feature failed on
  Linux because its existing go.mod/go.sum omit go-sysconf requirements/checksums.
  This is recorded in CLAIMS.md for core-agent; no dependency or application
  changes from that feature are included in this CI/CD commit.
- Docker is not installed locally, so container builds, Linux race execution,
  hosted runner execution, GHCR push and GitHub Release publication were not run.
  The workflows provide these checks after the commit is pushed. No remote
  repository settings, tags, running service, configuration or data were changed.

The current user explicitly requires a commit after completed changes. Only the
CI/CD files and this agent's claim/handoff entries are staged, preserving earlier
uncommitted collaboration work.

## 2026-11-12T15:40:16+08:00 — Preserve application baseline for archive hardening

The user requested the full reliability plan. The working tree contains previously completed but uncommitted application features (personal accounts/quotas, comment continuation, scheduling and performance changes). Preserve these application sources in an explicit baseline commit before implementing hardening so later changes can be reviewed and rolled back independently. Unrelated scratch files and runtime data/configuration are not part of this baseline. Windows maintained-source build, vet and internal tests passed during the audit; Linux dependency closure is a known pending issue to fix in this work.

## 2026-11-12T15:50:08+08:00 — Enforce archive observation correctness

Implemented per-CID, epoch-idempotent danmaku reconciliation with matching missing-set confirmation and atomic acknowledgement; fallback list.so never authorizes disappearance. Added durable collection status and failure reporting. Snapshot errors now propagate before parsing, CC responses are captured, and new raw bodies use bounded hash sharding with file sync. Added checksummed ordered migrations and future-version refusal while preserving legacy repair compatibility. Regression tests cover cross-CID false confirmation, replay, degraded coverage, snapshot failures and future databases. No production database or service was changed.

Validation: maintained-source build and vet, all internal tests, and store/biliapi/collector race tests passed. The new regressions now pass against the fixed implementation.

## 2026-11-12T16:09:19+08:00 — Introduce portable immutable media identities

Implemented v17 assets, current page projections with retained history, frozen legacy bindings and separate local visibility. New downloads use content hashes and policy-specific working paths; old media is indexed in place only for unambiguous bindings. Added root-relative path resolution, checksum verification, CID-scoped CC/plugin/XML outputs and correct P2 STRM URLs. Rebuilding includes downloaded gone videos. Range responses are validated and ignored Range restarts are writable. Historical snapshots remain consumable after hash sharding. Validation: maintained-source build/vet and all internal tests passed; seven relevant packages passed race checks. New tests cover portable historical keys, symlink boundaries, same-size corruption, deduplication and the original download/export regressions. Production data/config/service remain unchanged.

## 2026-11-12T16:29:54+08:00 — Make runtime configuration transactional and observable

Added v18 database-backed runtime settings, immutable runtime snapshots and serialized publication across readers. Configuration and default-library changes persist together; stale revisions and environment-controlled edits are rejected. Startup YAML is preserved, with strict parsing, JSON environment arrays and atomic explicit-file saves. Fixed ID-based library rename and validation. Settings UI sends only changed fields and displays pending restart state and correct persistence information.

Validation: full maintained-source build/vet/internal suite passed; config/server/app/jobs/collector/downloader race suites passed. Browser plugin was not available, so temporary Playwright with installed Chrome verified the actual isolated service: settings save/reload, desired versus running concurrency, library rename identity, 1440x980 and 390x844 screenshots, no mobile document overflow, and no console/page errors. Both inline scripts passed node --check. QA artifacts are outside the repository in Temp/bili-hardening-qa-20261112; production service and data were not changed.

## 2026-11-12T16:56:29+08:00 — Add exclusive ownership and verified archive recovery

Added an OS-backed archive writer lock, deterministic application cleanup and bounded HTTP/plugin shutdown. Added read-only check/catalog commands, consistent SQLite backup, private file manifests, checksum verification, staged restore into new destinations and portable relocation with the source retained. Restored outputs regenerate node-local paths and disable automatic plugin/site startup pending configuration review. Recovery tests cover corruption rejection, existing-directory refusal, read-only checking and active-writer exclusion. Maintained-source build/vet and all internal tests passed.

During validation one build command accidentally replaced the ignored root executable. It was rebuilt from the preserved f5776af application baseline in an isolated worktree; no production process was restarted and no archive/configuration data changed. Subsequent runnable builds target Temp explicitly. Old binaries predate the advisory lock, so the first upgrade and maintenance operations require the old service to be stopped. Full backups contain private node state; content catalogs deliberately exclude credentials, sessions, local paths, jobs and quotas.

## 2026-11-12T17:01:49+08:00 — Isolate installation credentials and plugin capabilities

App startup now rotates the recognized legacy console seed while preserving custom accounts, persists generated playback/JWT credentials in an atomically synced private file, and shares live credentials between playback adapters. Password changes persist through the private vault and invalidate old playback tokens; no fixed signing fallback remains. Plugins receive a random process-local read-only archive capability, not the administrator token. Startup relative filesystem paths resolve against the config file directory. Removed the default-password shortcut from login and updated test fixtures to use immutable runtime configuration.

Validation: maintained-source build/vet, all internal tests and credential/app/server/adapter race suites passed. Tests verify durable seed rotation, custom-user preservation, password-dependent signing keys and denial of plugin administration. The next upgraded startup will write installation credentials; this implementation session has not opened or changed the production archive. Protect credentials.json and private backups with the data directory's Windows ACL or Unix owner permissions.

## 2026-11-12T17:09:34+08:00 — Persist deliveries and fail closed on queue state failures

Added schema v19 immutable archive events and per-target delivery state with bounded retry backoff. Download projection and event insertion are one SQLite transaction. Archive producers report persistence errors; the owned delivery worker replays plugin and media refresh work after restart, including explicit/personal downloads. Plugin envelopes include event IDs; append summary/relation operations have atomic receipts and replay-content checks, while process or operation failures remain retryable and audited.

Queue startup now refuses failed recovery. Initial and terminal database state changes retry transient failures; prolonged failure stops execution for durable recovery rather than silently losing jobs. A cooperative no-progress watchdog cancels stalled handlers without an immediate retry loop. Shutdown owns delivery and plugin work. Full maintained-source build/vet/internal tests passed. Relevant store/plugin race tests passed; a watchdog context-capture race found in the first run was corrected, then jobs/app race suites passed. Added regression coverage for transactional event rollback, reopen/replay, duplicate derived output, unavailable startup, terminal-write recovery and stalled jobs.

## 2026-11-12T17:18:25+08:00 — Own library projections and preserve source provenance

Schema v20 adds output ownership/intents, stable show groups/episodes and source tombstones with retained collection memberships. Rebuilds stage each library, propagate metadata/artwork/subtitle failures, reject unsafe/overlapping roots and publish atomic leaves. Stale cleanup only unlinks unchanged recorded outputs; manual/unmanaged conflicts are preserved and reported. First-generation exact matches can be adopted; pre-ledger stale files and former roots remain untouched. Current-CID media selection prevents stale P1 export. Shows include owner identity and retain names/numbers across older additions; collection layout now reflects all retained collection memberships.

Copy-mode media is linked cheaply in staging and copied only when publishing changed files. Media deliveries in a batch share one rebuild. Content checks still read managed regular files to validate ownership; large copy libraries trade verification I/O for integrity. Regression tests cover stale leaves versus user notes, manual changes, stable numbering, collection deletion provenance, protected roots and symlink ancestors. Maintained-source build/vet, all internal tests and media/store/app/server/metrics race checks passed. An existing socket-counter test exposed a scheduling assumption under load; it now waits for server StateIdle (after Write returns) before asserting counters, rather than assuming client receipt means the server counter is already updated.

## 2026-11-12T17:50:09+08:00 — Close portable I/O, resume validation and private recovery gaps

Added escaped SQLite file URIs for literal spaces/Unicode/# paths, checksum preflight before repair DDL, full snapshot reuse validation, current-CID playback selection and visible optional-component persistence errors. Stream staging now records selected-stream identity plus strong ETag/size, validates If-Range/Content-Range, restarts unvalidated partials and syncs data before checkpointing. Fixed zero-offset partial responses appending to stale bytes. Waiting personal downloads are nudged in the same download/event transaction.

Private writes now share an atomic synced utility with protected Windows owner/SYSTEM DACLs or Unix owner permissions; credentials, explicit config saves and cookies use it, and backup staging is private. Queue stall policy is configurable and exposed with restart feedback. Added admin-only delivery audit API, source-disappearance review candidates without repair, startup settings failure refusal and cleanup on CLI errors. Completed Linux/macOS dependency closure without changing pinned feature dependencies.

The actual restore smoke exposed missing startup-only YAML preferences. Configuration-aware backup/relocate now capture a private effective startup snapshot plus database settings and active external cookie/plugin files. Restore reads the snapshot without environment overrides during copying, rewrites node paths and preserves preferences; older data-only backups default automatic downloads/media output to disabled. Source configuration and data are retained.

Final validation: maintained-source readonly build, vet, every internal test and full Windows race suite passed. Six CGO-free Windows/Linux/macOS amd64/arm64 builds passed, with executable headers verified. Embedded JavaScript syntax passed. Temporary Chrome/Playwright tested 1440x980 and 390x844 settings/save/reload, running-versus-desired state, stable library rename, timeout control, no overflow and no console/page errors. API smoke verified default-password rejection, secret redaction, shared playback password persistence, JWT revocation and active-writer exclusion. Actual CLI check/export/backup/restore/relocate/catalog tests verified read-only checking, gone-video export, original P2 bytes, Unicode destinations, preserved hashes and source data, corruption rejection, restored-service credentials/settings/media and startup preference retention.

QA artifacts are in Temp/bili-hardening-final-20261112 and temporary binaries in Temp/bili-hardening-builds. Only scoped temporary services were stopped. No production archive, configuration, disappearance status or running service was changed; the earlier executable build mishap and baseline restoration remain recorded above. Docker and native Linux/macOS execution were not available/run; cross-builds and prepared CI cover those targets. No remote push, release or deployment was performed. Unrelated pre-existing raw documentation/performance/scratch files remain outside these commits. See docs/archive-recovery.md for first-upgrade and recovery behavior.

## 2026-11-12T23:16:16+08:00 — Add setup, core export and migration guides

Added a settings entry to an embedded responsive three-step guide. Configuration links lead to the existing account, Bilibili, collection, download and library controls. Admin-only guide metadata shows the current archive/config paths; migration commands use editable source/backup/destination paths and PowerShell literal quoting, and never execute filesystem operations from the page.

Added an admin-only core ZIP export with versioned NDJSON origin records for videos (including gone state), historical parts, comments, danmaku, statistics, original subtitle indexes, tags and official conclusions. Credentials/accounts/settings, plugin-derived records and node media paths are excluded. Actual media/raw/subtitle files remain explicitly outside this structured export; the migration guide uses the existing full private backup/restore/check path. A consistent SQLite read snapshot and bounded-memory row encoding build a private temporary ZIP before response headers. Only one export runs at a time; the read transaction is released before download and temporary files are removed afterward.

Validation: maintained-source build/vet/full internal tests and server race checks passed. Regression tests inspect the ZIP, retained gone records, origin-only tags, excluded private state and anonymous/plugin denial. Browser plugin not available: temporary Playwright/Chrome verified all steps, actual ZIP response, five migration commands, single-quote escaping, desktop/mobile screenshots and no document overflow or page errors. Artifacts: Temp/bili-guide-20261112. Production configuration/data/service were not changed.

## 2026-11-13T00:20:37+08:00 — Remove usable seed credentials and make legacy repairs atomic

Rechecked the supplied critical review against current HEAD. Several reported weaknesses had already been fixed, but fresh store migration still created the legacy password before App bootstrap rotated it. New stores now seed an unauthenticatable identity, with the private vault initializing its random password before exposure. Existing legacy passwords still rotate, and custom passwords remain intact.

Legacy baseline repair, column additions, FTS rebuild, personal-source migration, seed data and the baseline marker now share one schema executor transaction. Removed nested transaction boundaries and stale informational-version comments. A late injected migration failure proves all newly created tables roll back; initialization/reopen tests cover fresh and legacy accounts. Full maintained-source build/vet/internal tests passed. Production archives, configuration and services were not opened or changed; unrelated documentation/scratch remain preserved.

## 2026-11-13T00:38:54+08:00 — Persist collection rounds and gate freshness on evidence

Added schema v21 run/component/snapshot-link ledgers: every archive attempt records started/finished/failed/cancelled/interrupted state, raw snapshot references, structured-stage completion, coverage eligibility and reconciliation acknowledgement. Snapshot context now follows actual API requests. New collector instances install the raw hook by default. Degraded danmaku, capped/failed comments and malformed subtitle entries cannot silently count as completed refreshes; intentional incremental comments remain a separate successful scope. Metadata and its stats sample commit together.

Round completion, validated per-component freshness and completion events commit together. Comment/danmaku reconciliation checks persisted coverage and writes acknowledgement in the same transaction as disappearance marks. Restart recovery preserves interrupted attempts. Admin video details expose bounded history and return an error if audit storage is unavailable. Gone-state persistence errors now propagate. Migration repair plus all version transitions now share one startup transaction, preventing baseline DDL from surviving a later migration failure.

Validation: full maintained-source build/vet/internal suite passed, plus store/collector/biliapi/app/server race tests. Fault injection covers stats failure, reconciliation acknowledgement failure, outbox failure and interrupted attempts; regressions cover partial fallback timestamps/raw evidence, history API failure and late version rollback. Existing origin records remain retained. No production archive/configuration/service was used or changed.

## 2026-11-13T00:44:16+08:00 — Claim queued work atomically and fence stale executions

Schema v22 adds persistent job claim generations. Claiming queued→running and advancing its generation commit atomically; a duplicate/stale ready entry cannot invoke a handler. Progress and terminal transitions require the current generation and running state, so an interrupted worker cannot overwrite its successor or reopen a terminal job. Recovery requeues and loads its full snapshot in one transaction. The manager executes through a narrow repository interface instead of direct state SQL; the archive-level exclusive process lock remains the deployment ownership boundary.

Validation: full maintained-source build/vet/internal tests and store/jobs/app race checks passed. New tests exercise 12 concurrent claimers, stale owner fencing after recovery, late progress, generation-write rollback and duplicate ready entries. Existing large-backlog, cancellation, panic, retry and priority suites remain green. No production state was used.

## 2026-11-13T00:53:32+08:00 — Publish plugin subscriptions atomically and constrain process context

Fixed the real disk-manifest/outbox mismatch: serialized manifests used PascalCase Events while durable subscription SQL read lowercase events, silently omitting delivery targets. Manifests now use explicit JSON fields, with legacy-casing lookup retained for future events. No historical event is retroactively dispatched from current subscriptions.

Registry reload validates a complete snapshot and commits database updates transactionally before replacing the in-memory snapshot; invalid scans and injected persistence failures preserve the last working registry and user settings. Process environments now contain OS/interpreter essentials and explicit pass_env/env values, with platform-correct variable identity. README clarifies that plugins are trusted OS programs, not a sandbox. Protocol errors remain failures despite exit code zero, with bounded error retention; direct dispatch now logs registry/audit persistence errors.

Validation: full maintained-source build/vet/internal tests passed, plus plugin/store/app race tests. Regressions exercise actual disk manifest → persisted delivery → replay, legacy casing, reload rollback, invalid fields/identities, user-setting retention and explicit secret forwarding. Production data/configuration/service were not used or changed.

## 2026-11-13T00:55:34+08:00 — Reject synthetic completion during collection finalization

Follow-up invariant checks found that a caller could leave a component running and finalize its round as complete. Finalization now refuses unfinished/failed component evidence, requires a structured-stage timestamp before advancing freshness, and records unfinished partial stages as failures. Missing/closed rounds and wrong epochs no longer report successful component starts. Completion states are validated before writes. No schema change is needed.

Validation: full maintained-source build/vet/internal suite passed. Fault regressions verify rejected finalization leaves both audit and clocks unchanged, partial completion retains explicit failure, and a completed round rejects new stages. This tightens the persisted state machine rather than relying on collector booleans.

## 2026-11-13T00:59:47+08:00 — Protect private file identities at the public media boundary

Isolated regression tests first reproduced HTTP 200 disclosure when active cookies/config/backups/logs/plugin manifests were configured under media, or private root files were hardlinked into it. Media serving now excludes these known active file identities and configured plugin subtrees, rejects private atomic-write staging names and alternate-stream syntax, and fails closed when identity checks cannot complete. A dedicated module owns the publication checks. Responses retain a verified open handle instead of reopening a checked pathname.

Guest media playback remains public as designed. Range/HEAD, relative archive roots and legitimate literal-dot filenames continue to work. All new security fixtures now pass, including actual Windows hardlinks and a symlink escape. Full maintained-source build/vet/internal tests passed. This is a publication boundary, not isolation from trusted local code copying private bytes. No production files or service were used.

## 2026-11-13T01:06:31+08:00 — Close critical-review follow-up with measured evidence

Completed the focused P0/P1 changes in six separate implementation commits. Added docs/reviews/2026-11-13-critical-review.md mapping each supplied finding to current behavior, implementation/test evidence and remaining architectural limits. Updated ARCHITECTURE section 5 from the stale v15 heading to enforced v22, with migration history and new ledgers, preventing the documentation drift described in the review. Marked the active claim done and left a morning handoff.

Final validation passed: maintained-source readonly build/vet/all internal tests, full Windows internal race suite, empty gofmt output and six CGO-free Windows/Linux/macOS amd64/arm64 cross-builds. Temporary real-service smoke verified anonymous Range, private cookie/config/hardlink denial, random bootstrap/legacy-password rejection, active writer exclusion, repeated v22 startup/checksum stability, crash-recovered job claims/interrupted collection attempts and offline check. The smoke's first assertion assumed the lock message contained 'owned'; the actual correctly rejected message says 'archive is in use', so the harness was corrected to assert the nonzero result and inspect the diagnostic. No product fix was needed for that harness assumption.

Artifacts are under Temp/bili-critical-review-20261113. No production archive/configuration/credentials/service or root executable was changed during this follow-up. No deployment, push, Docker run or native Linux/macOS execution was performed. Process plugins remain trusted OS code; central composition/broader DB exposure and sustained scale validation are explicitly documented as remaining work. Unrelated existing documentation/performance/scratch changes remain untouched and unstaged.

## 2026-11-14T00:50:00+08:00 — Define contribution, version and release conventions

Added CONTRIBUTING.md as the development policy, an Unreleased changelog and EditorConfig defaults. The policy distinguishes completed commits from authorized releases, defines stable/alpha/beta/rc names and future development build identity, and scopes naming rules to new code while retaining existing identifiers and wire contracts. Product, schema, export and plugin versions remain independent.

Updated the agent quick reference, coordination gate and README links to use maintained source roots, readonly dependencies, isolated test outputs and current user-authorized per-change commits. Registered workflow-agent ownership; unrelated documentation, performance, scratch and verify-backend.ps1 work is retained unstaged. No tag, push, publication or production restart is part of this change.

Validation: maintained-source readonly build, vet and all internal tests passed; gofmt reports no source paths and git diff --check passed. This documentation commit establishes the policy; following implementation commits will connect the shared checker, development identity and release guards to it.

## 2026-11-14T00:54:56+08:00 — Share the development gate between local work and CI

Added scripts/check.py using only Python's standard library: readonly gofmt inspection, maintained-source build/vet/tests, Python tooling regressions, optional full race tests and git diff whitespace checks. It uses explicit package roots, a CGO-free build, readonly Go dependencies and a configured proxy with a project fallback; Windows can locate the standard user Go installation. The executable returns nonzero immediately after a failed stage. Existing verification/performance scripts remain untouched.

Linux and Windows CI now invoke that same entrypoint, with Linux opting into race checks. Contribution/agent/coordination/README/CI documentation points to the shared command. Four regressions verify nonmutating formatting with real gofmt, runtime/scratch exclusion, failure propagation and opt-in CGO-enabled race execution. The first fixture run exposed Windows newline translation in the test's supposedly formatted file; the fixture now writes exact LF bytes, and the complete gate passes.

Validation: python scripts/check.py passed (build, vet, all internal/cmd tests, four Python regressions and diff checks); actionlint passed for the modified CI workflow. Hosted CI, container execution and remote publication were not run. Production data, configuration, root executable and services are unchanged; unrelated work remains unstaged.

## 2026-11-14T00:57:31+08:00 — Distinguish development builds from release versions

Replaced the stale default release literal with the dev sentinel while preserving main.version and the existing linker injection interface. A small internal/buildinfo module resolves unstamped builds from Go's embedded Git metadata as 0.0.0-dev+g<12-character revision>[.dirty]; source archives or unavailable/invalid VCS metadata fall back to 0.0.0-dev. It runs no Git process at runtime. Explicit release/CI versions pass through unchanged, and both CLI version output and the usage header use the same resolver. Existing identifiers, configuration and wire contracts are retained.

Validation: the full shared development gate passed, including build identity regressions for clean/dirty/missing/invalid metadata, other VCS kinds and injected values. Three actual temporary Windows binaries verified stamped development output, -buildvcs=false fallback and injected 0.2.0-rc.1 output, including matching usage headers/exit codes with a deliberately missing config path. Artifacts: Temp/bili-workflow-20261114-sfby52g5/build-identity.json. No production archive, config, executable or service was used or changed; no version tag was created.

## 2026-11-14T01:08:00+08:00 — Include staged changes in the verification boundary

Final review found that plain git diff --check only covers unstaged edits. The shared gate now checks both the working diff and the index, so staging a file cannot hide a whitespace failure. A real temporary Git repository regression stages a new file with trailing whitespace and verifies rejection without rewriting it; the fixture controls its own whitespace setting and captures the intentional failure output. Contribution guidance states both scopes.

Validation: the full shared gate passed with all maintained Go packages and 18 Python tooling regressions across the current worktree; the five checker regressions also passed after isolating the fixture's output/configuration. The optional full Windows race gate had already passed on the unchanged Go source. Release-policy implementation remains under the active claim for its separate commit; unrelated existing files remain unstaged. No production state or remote repository was changed.

## 2026-11-14T01:14:15+08:00 — Enforce official release names and refuse published-version rewrites

Centralized official tag parsing and release metadata in scripts/release.py. Stable tags require vMAJOR.MINOR.PATCH; previews accept only lowercase alpha/beta/rc with a positive, non-leading-zero counter. OCI-compatible lengths and existing archive/version injection formats are retained. The generic local packaging interface still accepts 0.0.0-ci and compatible prerelease versions; no redundant VERSION file or automatic commit-to-release bump was introduced.

The workflow checks published state during metadata validation and independently in the image/asset jobs, covering reruns with cached successful jobs. Published versions are refused; only unpublished drafts may replace assets. Preview metadata omits latest, final release flags explicitly preserve preview classification, and API/transport/response failures stop the operation. A by-tag 404 requires successful release-list read access so a hidden permission error is not treated as absence. Asset upload also checks isDraft immediately before using --clobber. These are retry guards, not a transaction across GHCR/GitHub or a lock against manual outside publishers; the CI guide documents that boundary and annotated-tag preparation.

Validation: the final shared gate passed with maintained-source readonly build/vet/all Go tests, 19 Python tooling regressions and staged/unstaged whitespace checks; full Windows Go race tests passed on the same Go source. Both workflows passed actionlint. Actual YAML metadata/image-guard/publish script bodies passed eight isolated cases using a local API and recording gh stub: stable/preview draft retries, new draft, published release refusal, API outage, masked permission 404, publication between checks and invalid channel. Rejected cases issued no upload/create/edit commands. Local documentation links resolve.

Built all six real CGO-free archives for Linux/macOS/Windows amd64/arm64 and checked names, exact public contents, executable headers, tar permissions and SHA-256. The unchanged --version/--os/--arch/--output CLI built an additional Windows 0.0.0-ci archive in a path containing spaces; the extracted binary printed exactly bili-saver 0.0.0-ci without creating runtime data. Earlier native identity smokes verified development/dirty, no-VCS fallback and injected release output. Evidence: Temp/bili-workflow-20261114-sfby52g5 (build-identity.json, workflow-validation.json, packaging-validation.json and verifier).

Marked the claim done and recorded the morning handoff. All development/version changes are committed in coherent local units, each with a timestamp and UTC offset here. Production data/configuration/credentials/root executable/services and unrelated existing work were preserved. No tag, push, external image/release publication or deployment occurred. Hosted Actions, Docker and native Linux/macOS execution were not performed locally.

## 2026-11-15T03:31:20+08:00 — Experiment 01: repeatable acceptance evidence

Frozen hypothesis and decision: docs/experiments/cycle-2026-11-15.md. Added one configurable command for four core journey slices, raw events and exact source/environment metadata. Named tests must really pass; missing/skipped/failed results reject the run. Fixed period and candidate each passed all four journeys. The full gate passed build/vet/all Go tests and 20 Python regressions; final claim whitespace was corrected and git diff --check passed. Artifact root: %TEMP%/bili-experiments-20261115. This establishes reproducible evidence, not measured product performance or full real-network/user comprehension. No production operation.

## 2026-11-15T03:33:07+08:00 — Experiment 02: fix: reject relocation into the original archive

Accepted. Baseline falsely succeeded for nested relocation; candidate rejects it without creating destination. Normal sibling relocation and unchanged source pass, with full gate green. Hypothesis, baseline, frozen acceptance, rollback and limitations: docs/experiments/cycle-2026-11-15.md. Full shared gate passed; evidence: %TEMP%/bili-experiments-20261115/r02-gate.txt. Temporary fixtures only; no production or publication changes.

## 2026-11-15T03:34:18+08:00 — Experiment 03: fix: preserve literal plugin resource paths in backups

Accepted. Baseline failed the legitimate nested plugin resource regression. Candidate backs up and restores identical bytes and rejects nonportable traversal/absolute/separator aliases. Full archiveops and shared gate pass. No schema change. Hypothesis, baseline, frozen acceptance, rollback and limitations: docs/experiments/cycle-2026-11-15.md. Full shared gate passed; evidence: %TEMP%/bili-experiments-20261115/r03-gate.txt. Temporary fixtures only; no production or publication changes.

## 2026-11-15T03:35:26+08:00 — Experiment 04: fix: preserve safe restore defaults after runtime overrides

Accepted. Both legacy and config-aware baseline probes re-enabled hosted sites/plugins from DB overrides; legacy also re-enabled download/media. Candidate keeps node services disabled and legacy output disabled after DB settings reload, while config-aware download/media preferences remain. Full gate passes. Hypothesis, baseline, frozen acceptance, rollback and limitations: docs/experiments/cycle-2026-11-15.md. Full shared gate passed; evidence: %TEMP%/bili-experiments-20261115/r04-gate.txt. Temporary fixtures only; no production or publication changes.

## 2026-11-15T03:36:20+08:00 — Experiment 05: fix: exclude backup destinations from external plugin inputs

Accepted. Baseline published a backup containing its own staged DB/config through external plugin traversal. Candidate rejects overlap before staging; normal external plugin recovery passes. Full gate and four journeys pass; fixed period r01 records also pass with the same inputs. Five accepted changes reached: core journey checkpoint completed; no speed claim. Hypothesis, baseline, frozen acceptance, rollback and limitations: docs/experiments/cycle-2026-11-15.md. Full shared gate passed; evidence: %TEMP%/bili-experiments-20261115/r05-gate.txt. Temporary fixtures only; no production or publication changes.

## 2026-11-15T03:37:38+08:00 — Experiment 06: fix: report foreign key damage during offline archive checks

Accepted. Baseline reported a dangling tag reference as healthy with zero issues. Candidate sets DatabaseOK=false and reports it; digest before/after is identical and clean backup/restore still passes. Full gate green. The added readonly scan has unmeasured large-library cost; no performance win claimed. Hypothesis, baseline, frozen acceptance, rollback and limitations: docs/experiments/cycle-2026-11-15.md. Full shared gate passed; evidence: %TEMP%/bili-experiments-20261115/r06-gate.txt. Temporary fixtures only; no production or publication changes.

## 2026-11-15T03:38:37+08:00 — Experiment 07: fix: require a complete single backup manifest document

Accepted. Baseline silently ignored a second JSON value and trailing garbage. Candidate rejects both while accepting whitespace and ordinary generated manifests. Full gate passes. No version-1 fields changed. Hypothesis, baseline, frozen acceptance, rollback and limitations: docs/experiments/cycle-2026-11-15.md. Full shared gate passed; evidence: %TEMP%/bili-experiments-20261115/r07-gate.txt. Temporary fixtures only; no production or publication changes.

## 2026-11-15T03:39:26+08:00 — Experiment 08: test: record rejected cancellation publication hypothesis

Rejected product change. Three baseline repetitions already returned context.Canceled for both operations, published no destination and retained usable source and backup. No production logic changed; keep the behavioral regression. Full gate passed. This tests pre-cancellation only, not power loss or cancellation during a write. Hypothesis, baseline, frozen acceptance, rollback and limitations: docs/experiments/cycle-2026-11-15.md. Full shared gate passed; evidence: %TEMP%/bili-experiments-20261115/r08-gate.txt. Temporary fixtures only; no production or publication changes.

## 2026-11-15T03:40:40+08:00 — Experiment 09: test: record rejected missing media false-health hypothesis

Rejected product change. Three baseline repetitions already reported the missing video/asset, preserved the entire DB digest and unrelated snapshots, and did not recreate media. Keep the fault regression without changing correct recovery semantics. Full gate passes. A manifest remains a byte-copy guarantee, not an archive-completeness guarantee. Hypothesis, baseline, frozen acceptance, rollback and limitations: docs/experiments/cycle-2026-11-15.md. Full shared gate passed; evidence: %TEMP%/bili-experiments-20261115/r09-gate.txt. Temporary fixtures only; no production or publication changes.

## 2026-11-15T03:41:50+08:00 — Experiment 10: test: record rejected raw snapshot corruption hypothesis

Rejected product change. Three baseline repetitions already detected a corrupted gzip CRC and retained the exact damaged bytes. Regression retained; no product edit. Full gate passes. Three consecutive recovery-risk probes produced no reproducible improvement, so stop this route and switch to fixed-workload allocation and broader journey fixtures. Hypothesis, baseline, frozen acceptance, rollback and limitations: docs/experiments/cycle-2026-11-15.md. Full shared gate passed; evidence: %TEMP%/bili-experiments-20261115/r10-gate.txt. Temporary fixtures only; no production or publication changes.

## 2026-11-15T03:44:09+08:00 — Experiment 11: perf: record rejected per-copy buffer reuse experiment

Rejected candidate and restored only its owned backup.go diff. B/op fell 8724864 to 6364472 (10 files), 81182748 to 55201148 (100), and 403255772 to 272358048 (500), just 27-33% versus frozen 60%. Early futility stops remaining repetitions; no speed conclusion from one noisy pair. Raw results and rejected patch retained in Temp. Keep fixed-workload benchmark; full gate passes on restored product source. Hypothesis, baseline, frozen acceptance, rollback and limitations: docs/experiments/cycle-2026-11-15.md. Full shared gate passed; evidence: %TEMP%/bili-experiments-20261115/r11-gate.txt. Temporary fixtures only; no production or publication changes.

## 2026-11-15T03:45:58+08:00 — Experiment 12: fix: retain source retryability after enqueue or state write failure

Accepted. All six old-version queue/state fault cases returned false success. Candidate returns errors, preserves watch/retryability, and retries with exactly one durable child after fault removal. Full gate, app/jobs race and four journeys passed; six fault cases are now in the failure-retry journey. No state-write transaction redesign or upstream pagination completeness claim. Hypothesis, baseline, frozen acceptance, rollback and limitations: docs/experiments/cycle-2026-11-15.md. Full shared gate passed; evidence: %TEMP%/bili-experiments-20261115/r12-gate.txt. Temporary fixtures only; no production or publication changes.


## 2026-11-15T03:50:59+08:00 — Review archival guarantees independently with reproducible counterexamples

Added an independent engineering review based on application commit 2424d1f2d688e438fcd044d64ac0cb2e25d7a38d. Fresh source traces and isolated probes establish seven baseline defects: short-link request boundaries, false dynamic disappearance on incomplete pagination, source completion after failed child enqueue, silent source pagination truncation, library deletion bypassing settings revisions, embedding provenance overwritten across producers and BUVID initialization returning false success after a transient error. A further latest-promotion ordering risk is explicitly static analysis. Two documented backup-manifest and writable-link limits are demonstrated separately without being relabeled as new undisclosed bugs. The report evaluates domain/transaction boundaries, configuration ownership, modularity, scale, upgrades and portability, with repair/acceptance priorities.

Added eight source-only probe templates and a standard-library Python runner. Templates are compiled as temporary Go overlays, leaving application files and normal CI unchanged. Runner validation reproduced nine expected failing functions/ten leaf scenarios, including the two optional boundary demonstrations. Initial and final normal development gates passed; the final worktree included 20 Python tooling regressions, partly from parallel experiment work. Report links/line anchors and Python 3.9 syntax passed. Original evidence: Temp/bili-independent-review-20261115-wp6udtl3; portable evidence: docs/reviews/evidence/2026-11-15.

A concurrent experiment task fixed R3 in commit 3e3cb727555b15bf730b50c55a78e6ad3e48f7b8. Independent revalidation with the same probe now returns an enqueue error while preserving watch=true and last_sync_at=0; it passes. The report records that addressed path and retains seven open findings (two P1, five P2). Other R1–R8 implementation files remain identical to the review base; app.go matches the verified fix. No parallel fixes are attributed to this review and no broad transactional-completion guarantee is inferred from that one passing regression.

Only this review's documentation, evidence and handoff are committed here. Ongoing experiment source/tests/docs/benchmarks and all pre-existing pending work are preserved. No application fix, production configuration/data/service change, live Bilibili request, tag/push/publication, Docker execution or native Linux/macOS validation was performed by this review. Claim marked done with a morning handoff.

## 2026-11-15T03:56:10+08:00 — Experiment 13: perf: reuse operation-owned backup copy and hash workspace

Accepted. Five development and period samples plus ten candidate samples use the exact same DB/files, checked by SHA-256 after every run. Median B/op: 10 files 8728916/8720860 ->556606; 100 files 81181824/81085588 ->2177612; 500 files 403288512/402835352 ->9575288 (development/period ->candidate). Candidate median times 67.76ms/443.82ms/2012.89ms satisfy both +15% budgets; ranges and every measurement are in docs/experiments/evidence/r13. Preliminaries with regenerated fixture DBs are retained separately and excluded from decision. Full gate and assets/archiveops race passed, including identity/cancellation/corruption/recovery assertions. This reduces allocation volume by 93.6-97.6%, not measured peak RSS; no cold-cache, p95 or production speed claim. Hypothesis, baseline, frozen acceptance, rollback and limitations: docs/experiments/cycle-2026-11-15.md. Full shared gate passed; evidence: %TEMP%/bili-experiments-20261115/r13-gate.txt. Temporary fixtures only; no production or publication changes.

2026-11-15T03:56:42+08:00: verified experiment/changelog/walkthrough files as UTF-8 and corrected PowerShell/Python default-encoding dash bytes in the experiment log before finalizing this unit. Product source and successful gate are unchanged.

## 2026-11-15T03:58:44+08:00 — Experiment 14: test: make dirty candidate journey evidence reproducible

Accepted verification improvement. Two dirty source contents with the same file name yield distinct SHA-256 inventories; source archives contain exact input bytes and exclude runtime/private trees. All four commands passed from the extracted candidate source, and the fixed-period common journey checkpoint passed. Full gate and Python snapshot fault regression pass. This is reproducibility evidence, not extra product behavior or benchmark performance. Tenth accepted experiment checkpoint completed; R13 cumulative resource budgets pass against period baseline. Hypothesis, baseline, frozen acceptance, rollback and limitations: docs/experiments/cycle-2026-11-15.md. Full shared gate passed; evidence: %TEMP%/bili-experiments-20261115/r14-gate.txt. Temporary fixtures only; no production or publication changes.

## 2026-11-15T04:01:20+08:00 — Experiment 15: test: verify recovery across multi-part historical and backlog tiers

Accepted verification capability. Small/typical/stress restore preserved 2/8/32 current parts plus one historical CID, 8/512/5001 exact long deleted comments and 8/128/5001 queued/running jobs. All present asset hashes matched, one missing asset was diagnosed per fixture, backlog recovery retained all entries, and source DB digests stayed unchanged. Full gate and four expanded journeys pass. Synthetic fixture outcome coverage improved; no runtime behavior or production capacity improvement claimed. Hypothesis, baseline, frozen acceptance, rollback and limitations: docs/experiments/cycle-2026-11-15.md. Full shared gate passed; evidence: %TEMP%/bili-experiments-20261115/r15-gate.txt. Temporary fixtures only; no production or publication changes.

## 2026-11-15T04:03:39+08:00 — Experiment 16: test: verify authenticated settings across full app reopen

Accepted verification capability. Real HTTP save/relogin and full App reconstruction preserve auto_download=false and concurrency=3, report old effective concurrency=2 until reopen, then effective=3 with no pending change; startup YAML bytes are unchanged. Initial harness incorrectly assumed revision zero; the API correctly returned 409, and the harness now reads the actual revision before saving. Full gate passes. Added an explicit settings-app-reopen journey alongside the original four; no OS reboot or novice-comprehension claim. Hypothesis, baseline, frozen acceptance, rollback and limitations: docs/experiments/cycle-2026-11-15.md. Full shared gate passed; evidence: %TEMP%/bili-experiments-20261115/r16-gate.txt. Temporary fixtures only; no production or publication changes.

## 2026-11-15T04:06:27+08:00 — Experiment 17: test: verify add queue collect and inspect as one journey

Accepted verification capability. Authenticated HTTP add persists a queued job before workers start; real source/archive workers complete, exact long comment/two CID projections persist, collection audit is complete, raw snapshots link to that run and authenticated detail returns the same title. Initial fixture lacked current fingerprint/signed-DM routes and an authenticated cookie, so correct safeguards rejected completeness; fixture was corrected, product guards unchanged. Full gate and app race pass. No live upstream, downloaded-media or novice-comprehension claim. Hypothesis, baseline, frozen acceptance, rollback and limitations: docs/experiments/cycle-2026-11-15.md. Full shared gate passed; evidence: %TEMP%/bili-experiments-20261115/r17-gate.txt. Temporary fixtures only; no production or publication changes.

## 2026-11-15T04:08:12+08:00 — Experiment 18: fix: reject invalid schema identities in offline recovery

Accepted. Old check and backup accepted all four malformed/negative markers and published backups; old restore also accepted a hash-consistent invalid marker. Candidate rejects each before publication, preserves source digests and retains normal recovery. Full gate and archiveops suite pass. Strict parsing matches startup; no schema migration or historical data rewrite. Hypothesis, baseline, frozen acceptance, rollback and limitations: docs/experiments/cycle-2026-11-15.md. Full shared gate passed; evidence: %TEMP%/bili-experiments-20261115/r18-gate.txt. Temporary fixtures only; no production or publication changes.

## 2026-11-15T04:10:58+08:00 — Experiment 19: fix: finish once-only sources after verified empty enumeration

Accepted. Baseline left verified-empty once-only sources watched and hid injected watch-write failure. Candidate disables only once-mode sources, keeps interval sources watched, queues no child and returns write errors without losing retryability. Targeted source regressions, full gate and current five/common-period four journey checkpoints passed (15th accepted checkpoint). No partial pagination policy or reserved core code changed. Hypothesis, baseline, frozen acceptance, rollback and limitations: docs/experiments/cycle-2026-11-15.md. Full shared gate passed; evidence: %TEMP%/bili-experiments-20261115/r19-gate.txt. Temporary fixtures only; no production or publication changes.

## 2026-11-15T04:14:54+08:00 - Experiment 19: withdraw provisional empty-source completion

Adversarial review supplied an empty page with has_more=true. The proposed local watch=false shortcut disabled a once source even though its resolver could not communicate authoritative completion. This violates the frozen guardrail, so the earlier provisional acceptance in db399d0 is superseded: rejected. Reverted only the owned App early-return patch, removed its pending changelog claim and replaced the positive-only fixture with a regression retaining monitoring on contradictory pagination. Full shared gate passed after withdrawal; original empty-once polling remains open pending the resolver completeness contract. Round 20 verification is still in progress. No reserved core file or production archive changed.

## 2026-11-15T04:22:25+08:00 — Experiment 20: test: complete evidence-led cycle with visible failure and HTTP recovery

Accepted verification capability. Same source's real worker persists queue failure and contextual error visible through jobs HTTP; after fault removal authenticated retry creates a distinct job and exactly one archive child, collects the exact comment, and retains the original failure audit. Final full shared gate with all Go race tests passes, five current journeys and four common period journeys pass. Fourteen shared fault/recovery probes produce nine expected failing baseline functions (eight repaired reliability defects) and fourteen passing candidate functions. Final five alternating fixed-input period/candidate samples per tier retain 93.6-97.6% allocation reduction; 10-file median time +5.35%, 100-file -7.09%, 500-file -2.49%, all within the frozen +15% budget. Raw evidence, every decision, costs and untested scopes are in docs/experiments/results-2026-11-15.md and evidence/final. Cycle complete: 15 retained (8 reliability, 1 allocation, 6 verification), 5 rejected, including withdrawn round 19. No production or publication operation; existing private core ownership respected. Hypothesis, baseline, frozen acceptance, rollback and limitations: docs/experiments/cycle-2026-11-15.md. Full shared gate passed; evidence: %TEMP%/bili-experiments-20261115/r20-gate.txt. Temporary fixtures only; no production or publication changes.

## 2026-11-15T04:23:13+08:00 - Complete the 20-round experiment cycle and handoff

Final decision count: 15 retained (8 reliability fixes, 1 measured allocation improvement, 6 verification capabilities), 5 rejected. Round 19 was withdrawn after a contradictory-page counterexample; its limitation remains open. Marked the claim done after the final full shared gate with race, current/common-period journeys, paired 14-function fault comparison and final alternating fixed-input resource measurements passed. Round-20 commit: 7f260e1. Selected raw evidence and the costs/limits/baseline accounting are in docs/experiments/results-2026-11-15.md; exact source snapshots and fixed data remain in Temp/bili-experiments-20261115. No further source changes followed those checks, so no redundant full suite was run for this documentation-only handoff.

All changes are local commits. Production archive/configuration/credentials/executable/services, unrelated pending files and private core ownership were preserved. The takeover notice was not exercised. Remaining independent review candidates, live upstream/real-media/OS-crash/hosted CI/platform and human-comprehension limits are explicit in the result report.

## 2026-12-19T13:13:12+08:00 - Archive storage analysis

Added an administrator view under Overview → Storage. The existing ten-minute background scan now groups files by purpose and extension, retaining only the five largest relative paths per group. Counts and logical bytes have separate denominators so large collections of small avatars remain visible. The view explains the current avatar selection and links to collection settings. Details stay out of the two-second dashboard payload. A separate CSV download streams a fresh traversal with cancellation and a single concurrent export. Changes during traversal can affect totals. Output libraries, logs and symlinks are excluded.

Passed python scripts/check.py --race, including grouping, CSV, cancellation, and 500,001 simulated avatar entries. Chrome with a temporary local service and administrator session at 1280 and 390 px verified sorting, file samples, extension grouping and CSV downloads with 16 fixture avatars. An earlier header-only browser run canceled the download. No live archive scan, production restart or deployment.

## 2026-12-19T13:36:21+08:00 - Administrator storage cleanup

Added optional cleanup in the storage analysis dialog. Administrators can preview non-uploader faces, uploader faces, generated card avatar caches and compressed service logs by modification age. Nothing is selected initially. The default preserves the most recent 30 days. Only canonical files in dedicated directories qualify. Video, raw data, accounts, database records, download checkpoints and active logs are outside the selection.

A background scan holds a compact in-memory list for 15 minutes. Explicit confirmation consumes the preview. The worker checks directory identity, owner membership at execution start, regular file type, size and modification time. It skips detected changes and reports logical bytes, skips and failures. This is a metadata check, not a content comparison. Stop prevents further work without undoing completed removals. Restart drops the plan. Cleanup invalidates disk and archive statistics, including scans that started before cleanup.

Passed python scripts/check.py --race. Temporary archive tests covered scope, age, protected files, changed owners, modified files, expired and repeated requests, cancellation and directory links. Chrome at 1280 and 390 px verified preview, reset, confirmation, deletion of 16 fixture avatars, preservation of a video and refreshed counts. No production cleanup, deployment or large-scale deletion benchmark.

## 2026-12-19T14:22:21+08:00 - Explicit cleanup of archived components

The user explicitly authorized cleanup of archived videos, comments, danmaku, raw responses and download checkpoints. This creates a manual administrator exception to retention. Automatic reconciliation still preserves disappeared content. The new options start unchecked and require an additional confirmation. Preview separates file bytes from database record counts. SQLite can reuse freed pages without shrinking the database file.

The app excludes concurrent archive and download jobs and snapshot writers during archive removal. Cleanup rechecks the candidate set and index references at the original cutoff. Comments and danmaku use whole video groups, including disappeared entries, with corresponding FTS, sync state and freshness resets. Site posts, video metadata and external library outputs are preserved. The video projection is marked for re-download. Raw cleanup unlinks collection snapshot references and respects newer shared references. Resume state and partial files use a common directory age filter. Database updates commit before the associated file batch, so file failures can leave unindexed files. Stopping does not undo completed work. Previews are in memory and require space proportional to the archive index and matching files.

Passed python scripts/check.py --race. Temporary archive tests covered shared references, blocked writers, confirmation, rollback, record-only cleanup, protected recent groups and index consistency. Chrome at 1280 and 390 px verified all five categories, resetting the preview, confirmation gating, and a matching result of 4 files and 3 records in a temporary service. No production cleanup, deployment or large-scale deletion benchmark.

## 2026-12-26T18:50:41+08:00 - Functional coverage and archive consistency review

Reviewed local b28c3a2 against the advertised workflows. Added [the review](docs/reviews/2026-12-26-functional-review.md) and isolated replay scripts. The goal was to check user-visible outcomes against durable state, including incomplete upstream pages, current versus historical parts, library scope and the content passed to example plugins. The supplemental tests use Go overlays, local substitutes and a disposable Windows service to keep defect reproductions separate from the maintained suite.

The maintained race gate and five acceptance journeys passed. An uncached Go run reported 352 passing top-level tests and three skips. Additional checks reproduced 15 functional issues across the source, storage, CLI, library and plugin workflows. Two repeated downloads used one play URL response and produced both video and silent audio. A backup restored identical fixture media. The report distinguishes intentional negative assertions from gate results and records unverified integrations. No application source, production configuration, archive or service changed.

## 2026-12-26T18:58:47+08:00 - Functional review round 1 of 3

Used local HTTP responses and durable database checks to test whether disappearance, current media identity and once-only retries agree with reported completion. [Round 1](docs/reviews/2026-12-26-deep/round-1.md) records six new findings and further evidence for F1. Each of two overlay runs reproduced seven unexpected outcomes and four passing controls. The maintained python scripts/check.py gate passed. Only review artifacts were added. No operational changes.

## 2026-12-26T19:02:08+08:00 - Functional review round 2 of 3

Compared file availability, policy selection, restoration and media output under controlled source changes. [Round 2](docs/reviews/2026-12-26-deep/round-2.md) records six new findings. Two overlay runs each produced nine unexpected outcomes and seven passing controls. A separate CLI experiment reproduced removal and zero-byte replacement of a 43,441-byte independent copy during rebuild. The healthy control retained identical bytes. The maintained python scripts/check.py gate passed. All operations used isolated fixtures and a temporary executable.

## 2026-12-26T19:12:14+08:00 - Functional review round 3 of 3

Followed administrator retry, personal subscriptions, quota, recovered files, process plugins and CLI commands through to persisted results. [Round 3](docs/reviews/2026-12-26-deep/round-3.md) records nine new findings. The runner now also supports command-package overlays. After an early loopback reset the provider fixture reads each complete request before responding. Three race-enabled replays each produced 14 unexpected outcomes and 11 passing controls.

The [three-round summary](docs/reviews/2026-12-26-deep/README.md) groups 21 new findings from 52 distinct Go cases. Rechecked the first two rounds twice each with the race detector. The maintained python scripts/check.py --race gate passed. All work stayed in review and coordination files. No product changes or production operations.

## 2026-12-26T20:48:34+08:00 - D07 Reject missing or empty video inputs before publishing a replacement library

Regression passed for media including TestDeepR2LastGoodCopy.

## 2026-12-26T20:49:49+08:00 - D08 Verify cached asset bytes before reporting a successful download

Regression passed for downloader including AssetSelection/(unchanged|same-length-corruption).

## 2026-12-26T20:49:57+08:00 - D01 Scan past empty interior danmaku segments within the reported duration

Regression passed for collector including SparseSegments.

## 2026-12-26T20:50:13+08:00 - F2 Withhold dynamic disappearance on stalled or empty intermediate pages

Regression passed for collector including UnfinishedDynamicFeed.

## 2026-12-26T20:50:17+08:00 - D03 Require consistent follow totals and distinct season coverage before reconciliation

Regression passed for collector including FollowCoverage.

## 2026-12-26T20:50:42+08:00 - D02 Confirm anomalous comment gaps only when ordered missing IDs match

Regression passed for collector store including CommentConfirmation|CommentScan|Guarded.

## 2026-12-26T20:50:46+08:00 - D04 Keep the prior metadata and current parts when a refresh lacks identity

Regression passed for collector including PartTransition/next_(0|222).

## 2026-12-26T20:50:51+08:00 - F1 Reject incomplete favorites pagination before acknowledging a source

Regression passed for app resolver including PartialOnce|ContradictoryEmpty|OnceRetry/empty.

## 2026-12-26T20:50:55+08:00 - F3 Queue explicit missing downloads independently of metadata freshness

Regression passed for app including ExplicitDownload.

## 2026-12-26T20:51:24+08:00 - D14 Commit subscriber membership and automatic download intent atomically

Regression passed for app including SourceRetry|PersonalFirstScan.

## 2026-12-26T20:51:29+08:00 - D19 Record CLI source membership and personal download intent through the shared store

Regression passed for cli including CLISource/personal.

## 2026-12-26T20:51:36+08:00 - D20 Acknowledge CLI scans only after successful items and stop completed once sources

Regression passed for cli including CLISource.

## 2026-12-26T20:51:41+08:00 - D06 Use atomic scan completion for scheduled sources including verified empty lists

Regression passed for app including OnceRetry|EmptySource|VisibleFailure.

## 2026-12-26T20:51:45+08:00 - F4 Skip the uploads endpoint when a space subscription excludes videos

Regression passed for app including DynamicScope.

## 2026-12-26T20:52:24+08:00 - D05 Invalidate stale download metadata when current part identities change

Regression passed for collector including PartTransition.

## 2026-12-26T20:52:30+08:00 - F5 Exclude retired CID references from current download invalidation during cleanup

Regression passed for server including HistoricalCleanup|ArchiveCleanup.

## 2026-12-26T20:52:33+08:00 - D09 Check each downloaded current part including unindexed legacy files

Regression passed for archiveops including CoverageCheck|TestCheck.

## 2026-12-26T20:52:40+08:00 - D10 Preserve portable archive keys when a restore directory has a subtree name

Regression passed for archiveops archivepath including RestoredLocation|TestKey.

## 2026-12-26T20:52:45+08:00 - D11 Resolve current parts using the published video quality policy before insertion order

Regression passed for downloader including AssetSelection.

## 2026-12-26T20:52:50+08:00 - D12 Publish additional show parts and their CID subtitles under season extras

Regression passed for media including AllParts|LastGoodCopy.

## 2026-12-26T20:53:10+08:00 - D15 Use the current part resolver for both immediate reuse and worker recovery

Regression passed for app store including FileRecovery|PersonalDownloadRecovery|SharedFiles.

## 2026-12-26T20:53:14+08:00 - D16 Wake only quota waiters when releasing a failed transfer reservation

Regression passed for store including Backoff|DownloadQuota.

## 2026-12-26T20:53:25+08:00 - D13 Retry failed personal requests through the quota scheduler and report direct file reuse

Regression passed for app including DeepR3Retry|VisibleFailure.

## 2026-12-26T20:53:57+08:00 - F6 Advance the settings revision atomically when removing a media library

Regression passed for server including DeleteDefaultLibraryRevision.

## 2026-12-26T20:54:07+08:00 - F7 Scope a requested rebuild to one enabled library while validating all roots

Regression passed for media server including ScopedRebuild.

## 2026-12-26T20:54:11+08:00 - F8 Serialize device initialization and retry until the required cookie exists

Regression passed for biliapi including Buvid.

## 2026-12-26T20:54:16+08:00 - F13 Replace embedding provenance and timestamp together with vector bytes

Regression passed for store including EmbeddingProvenance.

## 2026-12-26T20:54:55+08:00 - F9 Return failure for rejected CLI inputs and unsuccessful archive or download work

Regression passed for cli including InvalidAddResult|CLIDelivery/add$.

## 2026-12-26T20:56:30+08:00 - D21 Drain ready CLI deliveries across batches and report deferred work on both commands

Regression passed for cli including CLIDelivery|CLISource.

## 2026-12-26T20:56:52+08:00 - D18 Propagate model provider failures to the durable delivery retry mechanism

Regression passed for app including DeepR3Providers.

## 2026-12-26T20:56:54+08:00 - F11 Build tag prompts from the actual video title and description

Regression passed for plugin fixtures.

## 2026-12-26T20:56:56+08:00 - F12 Use the video description when caption context is unavailable

Regression passed for plugin fixtures.

## 2026-12-26T20:56:59+08:00 - F10 Resolve transcription input by current CID and exact legacy part number

Regression passed for plugin fixtures.

## 2026-12-26T20:57:10+08:00 - D09 Avoid reporting the same missing indexed part twice in archive recovery checks

Regression passed for archiveops including RecoveryJourneyTiers|CoverageCheck.

## 2026-12-26T20:57:15+08:00 - F14 Compare video embeddings within one deterministic model and rank ties by video ID

Regression passed for app including SimilarityModel.

## 2026-12-26T20:58:01+08:00 - D17 Distinguish quota deferral from shared download waits and retry delays

Regression passed for app server including WaitReason|PersonalEndpoints.

## 2026-12-26T20:58:18+08:00 - F15 Expose authenticated text vector search using the configured embedding model

Regression passed for app including VectorQuery|SimilarityModel.

## 2026-12-26T21:13:54+08:00 - Verification of the 36 review fixes

Each local fix from the [initial review](docs/reviews/2026-12-26-functional-review.md) and [three follow-up rounds](docs/reviews/2026-12-26-deep/README.md) has an individual commit and a targeted regression entry above. D09 includes a second check after the full suite exposed duplicate diagnostics for an indexed missing part. The original replay runner now uses the three tests promoted to maintained packages without injecting another copy.

Build, vet, regular Go tests and 21 Python tests passed. The combined race gate timed out in two application journeys on the first run. With GOFLAGS=-p=2 and GOMAXPROCS=3, only TestVisibleFailureHTTPRetryJourney exceeded its deadline. The full app package then passed with race detection in isolation. No race was reported and no timeout or assertion was relaxed. Concurrent timing remains a limitation. All 11 initial Go cases and 52 follow-up cases passed. Six Python example tests, the executable smoke journey and three independent media-copy tests passed. Missing and empty inputs left 43,441 published bytes intact and returned exit code 1. The healthy rebuild returned 0.

The vector query route uses the enabled ai-search provider and its model. Without configuration it reports unavailable with an empty result. A local HTTP provider verified configured search, model isolation and delivery failures. No live account, external model, production dataset, production process or remote repository was used for acceptance. The Windows host reported build 26300. Other platforms and a dedicated Windows 10 22H2 machine were not tested.

### Replay the review checks

From the repository root with the project toolchain, Python, FFmpeg and a C compiler on PATH, run the following in PowerShell 7.

```powershell
$env:GOFLAGS = '-p=2'
$env:GOMAXPROCS = '3'
python scripts/check.py --race
# Isolate the timing-sensitive application package if needed.
$env:GOMAXPROCS = '2'
go test -race -count=1 ./internal/app
$initial = 'docs/reviews/2026-12-26-evidence'
$deep = 'docs/reviews/2026-12-26-deep'
pwsh -NoProfile -File "$initial/replay.ps1"
foreach ($round in 1,2,3) { pwsh -NoProfile -File "$deep/replay.ps1" -Round $round }
python -B -X utf8 "$initial/examples.py"
$exe = Join-Path $env:TEMP ("bili-review-" + [guid]::NewGuid() + ".exe")
go build -o $exe ./cmd/bili-saver
python -B -X utf8 "$initial/smoke.py" $exe
python -B -X utf8 "$deep/copy_recovery.py" $exe
```

## 2026-12-30T18:37:36.9118806+08:00 — Administrator-only console and multi-user alpha

The new admin.multi_user_enabled flag defaults to false, including on upgrades without an explicit value. Settings → System exposes the live switch. The console hides membership controls, shows the full archive and rejects ordinary logins and existing ordinary sessions while disabled. The login endpoint still accepts administrator credentials from a browser with an old member cookie. Tokens, administrator accounts and Bilibili profiles remain independent.

The scheduler checks source ownership once per owner per tick, keeps administrator and unowned sources active and leaves personal requests pending. Existing queued tasks can complete. Re-enabling restores access to retained state and resumes scheduling. No migration or data removal is needed.

### Administrator journey review

1. Sign in with the console bootstrap credentials, then connect Bilibili in Settings when needed. The two identities serve different purposes. The initial sign-in instructions are English on a Chinese screen. The mobile settings tabs require horizontal scrolling to find System.
2. Configure download preferences and media output. The most important outstanding issue is that Add preselects download even with global automatic downloads disabled. The test archived both parts and fetched both streams. Default the form to the saved policy and distinguish an explicit override from inheritance.
3. Paste a BV and choose the archive scope. Turning tracking off still shows periodic synchronization controls and explanatory text. Consolidate the choice into once or recurring and only show intervals for recurring work. Turning both tracking and download off produced a paused source, archived metadata and an available manual download action.
4. Inspect Jobs, Archive and Sources. A successful first archive had a video file and a completed job while the source still showed no last sync. Differentiate initial archive time from scheduled refresh. Show a direct link from completion to the archived item and identify the configured library or playback destination.

These observations document the remaining administrator workflow. The alpha switch does not change collection defaults or playback behavior.

Verification included python scripts/check.py --race, the standard gate and a fresh server race run after the stale-cookie login fix. Isolated Chrome checks at 1366×900 and 390×844 used a temporary database, simulated Bilibili responses and real local media processing. Both test services exited successfully. Live Bilibili, external playback and production deployment were outside the drill.

## 2026-12-30T18:39:26.7699436+08:00 — Admin workflow 1/8 — Inherit the global download setting when adding an archive

Omit the download override by default so future source scans also follow global policy. Explicit choices reset after submission. Chrome with isolated upstream verified metadata only with the global switch off and real two-part download with explicit opt-in. Server tests passed.

## 2026-12-30T18:40:12.3299697+08:00 — Admin workflow 2/8 — Unify one-time and recurring collection controls

Use one mode for monitoring and payload generation. Hide and omit stale interval values for one-time scans. Browser verified archived metadata with watch=false and mode once, then recurring with a 90-minute interval. Server tests passed.

## 2026-12-30T18:41:51.7543070+08:00 — Admin workflow 3/8 — Validate quality conflicts and enforce independent stream policies

Reject contradictory 4K edits atomically, show the proposed policy, enforce upper limits even on fallback, and request premium audio independently. HEVC now requires its own opt-in, including for previous AV1 users. Chrome tested invalid and valid settings and reload. Downloader, API, server and config tests passed.

## 2026-12-30T18:44:19.9370960+08:00 — Admin workflow 4/8 — Track collection progress and link directly to the resulting archive

Return submission IDs and poll the specific job while the result is visible. Follow a one-time scan through the matching video job so an early metadata write cannot imply the file is finished. Chrome verified two-part completion and direct archive and source links. Server tests passed.

## 2026-12-30T18:45:14.2235799+08:00 — Admin workflow 5/8 — Show first video archive and source scan times separately

Use batched video timestamps in the admin source list without changing when a scan is due. Dashboard and source views distinguish single scans from paused subscriptions. Chrome verified the periodic source before its first scan and a completed one-time scan. Server tests passed.

## 2026-12-30T18:46:25.7073281+08:00 — Admin workflow 6/8 — Show per-part stream details, file size and playback options

Match Bilibili asset records to current CID and storage path, show selection metadata separately from measured bytes, and offer setup when no player is configured. Chrome verified both parts with simulated stream IDs and real merged files. Server and downloader tests cover legacy and unrelated assets.

## 2026-12-30T18:47:25.8205997+08:00 — Admin workflow 7/8 — Guide administrators through first setup and verify the FFmpeg path

Open setup for empty archives and keep it available as a collapsed dashboard guide after collection. Use actual account, media and download settings. Look up the configured FFmpeg executable without executing it. Chrome verified navigation and before/after states, and Go tests covered missing and existing paths.

## 2026-12-30T18:50:09.4292144+08:00 — Admin workflow 8/8 — Group settings by workflow and fit all tabs on narrow screens

Group collection, download and media before account and system settings. Replace horizontal scrolling with a responsive grid and add keyboard selection. Chrome verified six panels at 320, 390, 768 and 1366 px, unsaved edits, reset and keyboard selection. The full scripts/check.py gate passed. Final embedded UI smoke covered setup, mocked QR, one-time collection, FFmpeg and per-part details. The fixture omits cover and avatar images. No live Bilibili login, external playback or production restart.

## 2026-12-30T18:55:09.6763984+08:00 — Integrate main histories for v0.1.0

Merged origin/main f275314 into an isolated release branch from 7cc4380. Preserved both benchmark suites and both activity logs. Backup computes a digest during copying and independently verifies staged bytes using shared scratch storage. Retained literal backup path validation and both digest APIs. Archive and asset tests and python scripts/check.py passed. No production or remote changes.

## 2026-12-30T18:56:25.0362264+08:00 — Versioned Compose downloads and first boot

Generate compose.yaml from validated release metadata and include it in both upload paths and SHA-256 checks. Restrict the release example to loopback and preserve the whole data mount. On serve only, initialize a missing configuration without overwriting existing files. Added a CI container restart check. Local development gate passed including 22 Python tests, YAML parsing and a separate Git Bash launch simulation with an isolated path and stub executable. Docker unavailable locally.

## 2026-12-30T18:57:31.2268250+08:00 — Prepare 0.1.0 release notes

Moved pending notes into the dated 0.1.0 entry, retained Unreleased, and documented binary and Compose installation, rollback, HEVC opt-in and the administrator-only default. Full scripts/check.py passed. No tag, push, remote release or deployment.

## 2026-12-30T19:04:48.0140909+08:00 — Retry the immutable release on compatible CI runners

Run 52736073257 exposed a cross-drive Windows relative-path test and a transient connection reset on first container startup. Use runner-local temp directories, retry startup GETs with a bounded timeout and retain both persistence assertions. A manual release retry resolves the existing tag to a SHA for validation, packaging and publishing and retains the published-release guard. Both workflows parsed and python scripts/check.py passed. No product changes or tag movement.
