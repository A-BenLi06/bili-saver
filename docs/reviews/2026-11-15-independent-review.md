# Independent engineering review — 2026-11-15

Reviewed application revision: `2424d1f2d688e438fcd044d64ac0cb2e25d7a38d`.
Recorded at: `2026-11-15T03:50:59+08:00`.

Review environment: Windows 10, PowerShell 7, project Go toolchain. Dates use
Asia/Taipei (UTC+08:00). Source, tests and isolated counterexamples were examined
afresh; earlier completion reports were not used as proof of correctness.

An independently running experiment task committed changes during this review.
At cutoff `3e3cb727555b15bf730b50c55a78e6ad3e48f7b8`, it had addressed R3's
reproduced enqueue-failure path. The same isolated probe was rerun and passed.
The other R1–R8 implementation files were compared with the review base and
remained identical. Concurrent commits and pending experiments are preserved
and are not claimed as this review's implementation or fixes.

The project has substantial archival safeguards and useful local operation
features. Its strongest supported operating model remains a supervised,
single-owner installation. Wider multi-user exposure and unattended bulk
ingestion need stronger end-to-end guarantees. The central weakness is that
individual components have acquired safeguards which their callers and adjacent
workflows do not consistently preserve.

The review base had eight actionable findings: three P1 and five P2. R1–R7 were
reproduced; R8 is a static workflow ordering finding. **At cutoff, R3's reproduced
path is addressed; seven findings remain open: two P1 and five P2.** Two additional
reproduced limitations are documented tradeoffs and are evaluated separately as B1/B2.

## Findings

### R1 — P1: Short-link normalization allows server-side requests through lookalike hosts and private redirects

Source: [resolver.go:224](../../internal/resolver/resolver.go#L224),
[resolver.go:200](../../internal/resolver/resolver.go#L200),
[admin.go:228](../../internal/server/admin.go#L228),
[server.go:163](../../internal/server/server.go#L163).

`Normalize` identifies short-link hosts with `strings.Contains(u.Host, "b23.tv")`.
A hostname containing that substring is sufficient to initiate HTTP access.
`ExpandShortLink` then limits only redirect count, accepting redirects to other
hosts and private addresses. Its HTTP client also has no independent total timeout.

The isolated probe supplied a lookalike hostname, routed its DNS-equivalent
connection to a local attacker fixture, and returned a redirect to a second
loopback fixture. The private fixture received one GET. Final parsing rejected
the resulting URL, after that request had already occurred.

This is a blind server-side request boundary failure. An authenticated ordinary
user can reach normalization through `POST /api/v1/add`; this finding does not
claim anonymous access or arbitrary response-body disclosure. Actual impact
depends on the services reachable by the host and their GET behavior.

Fix direction: validate parsed hostname, scheme, port and userinfo before the
first request; apply a destination policy to every redirect and resolved address;
set a bounded operation timeout. Preserve legitimate Bilibili redirect behavior
using an explicit policy. A successful final parse cannot retroactively authorize
earlier network side effects. Regression tests should include lookalike domains,
cross-host/private redirects, IPv6 and cancellation.

### R2 — P1: Incomplete dynamic pagination can establish false disappearance evidence

Source: [space_dynamics.go:110](../../internal/collector/space_dynamics.go#L110),
[space_dynamics.go:127](../../internal/collector/space_dynamics.go#L127),
[ops_space.go:90](../../internal/store/ops_space.go#L90).

`SyncSpaceDynamics` sets `full=true` for an empty item page, or for a missing or
repeated next offset, even when `has_more=true`. A non-progressing or contradictory
pagination response does not prove complete coverage. That flag reaches
`MarkSpacePostsGone`, which changes missing records' `deleted_at` values.

Both isolated cases began with three stored posts. A fixture returned only one
known post and then either an empty page with `has_more=true`, or a repeated
offset with `has_more=true`. Each call returned nil and marked the other two
posts disappeared. The bulk anomaly threshold does not protect these small sets.
Original rows remain physically retained; their disappearance metadata becomes
false. This is not a claim that the strengthened comment/danmaku guards were bypassed.

Fix direction: distinguish verified end-of-feed from budget exhaustion,
non-progress, truncation and malformed responses. Only verified completion may
authorize disappearance reconciliation. Persist/return partial outcomes, and
propagate persistence failures instead of collapsing them into a skipped boolean.

### R3 — P1: Failed child enqueue can complete and disable a once-only source

Status at cutoff: the reproduced enqueue-failure path was addressed by concurrent
commit `3e3cb727555b15bf730b50c55a78e6ad3e48f7b8`. Independent revalidation returned
an enqueue error with `watch=true`, `last_sync_at=0` and zero archive children.
The broader workflow/transaction acceptance below remains recommended; this
retest does not assert that the entire source workflow is now one transaction.

Source: [app.go:406](../../internal/app/app.go#L406),
[app.go:422](../../internal/app/app.go#L422),
[app.go:476](../../internal/app/app.go#L476),
[jobs.go:117](../../internal/jobs/jobs.go#L117).

`jobSyncSource` checks child `SubmitPrio` calls only inside `err == nil` branches.
Errors are discarded. It subsequently advances source state and, for `once`,
disables watching. Several final state writes also ignore their errors.

A temporary SQLite trigger rejected archive-job inserts while allowing other
operations. Synchronizing a one-video once-only source returned nil, created
zero archive jobs, advanced `last_sync_at` and changed `watch` to false. This
converts a retryable enqueue failure into durable success with no queued child.

Fix direction: make source discovery, durable child scheduling and source
acknowledgement an explicit workflow. Every required child must be durably
scheduled or known to be deduplicated before acknowledging enumeration. Return
enqueue/state errors and retain retryability. A source's enumeration completion
and the eventual completion of its children should be distinct, inspectable states.

### R4 — P2: Source expansion silently reports success at pagination limits

Source: [resolver.go:239](../../internal/resolver/resolver.go#L239),
[resolver.go:268](../../internal/resolver/resolver.go#L268),
[resolver.go:299](../../internal/resolver/resolver.go#L299),
[resolver.go:330](../../internal/resolver/resolver.go#L330),
[resolver.go:361](../../internal/resolver/resolver.go#L361).

Space, favorites, season and series expansion have fixed page caps. Reaching
the cap returns `out, nil`; `Expanded` contains only IDs and title, with no
completion reason or continuation. Callers cannot distinguish a complete source
from a bounded prefix.

The favorites probe returned 20 unique items per page and `has_more=true` on
every page. Expansion stopped at 200 pages / 4,000 items and returned nil.
The analogous space/season/series caps cover about 3,000 items at their configured
page sizes. These are code limits, not claims about current upstream limits.
Once-only callers can permanently stop with an incomplete source. Periodic
scans can repeatedly enumerate the same prefix without reaching the tail.

Fix direction: retain a safety budget but return structured completeness,
continuation and stop-reason information. Persist resumable discovery where
appropriate. Tests must exceed the limit and verify that incomplete coverage
cannot be acknowledged as a finished source.

### R5 — P2: Deleting the first library bypasses settings revision control and runtime synchronization

Source: [ops_libraries.go:181](../../internal/store/ops_libraries.go#L181),
[admin.go:1310](../../internal/server/admin.go#L1310),
[settings.go:38](../../internal/store/settings.go#L38),
[settings.go:82](../../internal/store/settings.go#L82).

The first library is implicitly treated as the global/default library.
Creation and updates advance `settings_revision`, but deletion only deletes
the library row. Its handler does not refresh the runtime configuration snapshot.
Deleting the first library changes the effective default while leaving both
the previous revision and previous runtime values visible.

With a first `movie/copy` library and second `show/hardlink` library, deletion
returned 200, revision stayed `2 -> 2`, runtime layout stayed `movie`, and
database-derived layout became `show`. A subsequent PATCH with the old If-Match
revision returned 200 and changed the remaining library's layout to `movie`.

Fix direction: route all library/global-setting mutations through one settings
service and revision transaction. Refresh the runtime snapshot after a successful
commit. Give the default library a stable explicit identity instead of allowing
`MIN(id)` to change the meaning of unrelated settings. Include concurrent/stale
create, update and delete cases in regression coverage.

### R6 — P2: Embedding upsert overwrites another producer while preserving the first producer's origin

Source: [schema.sql:226](../../internal/store/schema.sql#L226),
[ops_misc.go:412](../../internal/store/ops_misc.go#L412),
[bus.go:446](../../internal/plugin/bus.go#L446).

Embedding identity is `(entity_type, entity_id, model)`, omitting `origin`.
On conflict, only vector/dimension are updated. Two producers using the same
model/entity overwrite each other, and the row continues to attribute the new
vector to the first producer.

The probe wrote `[1,0]` from `plugin:first`, then `[0,1]` from `plugin:second`.
One row remained with `origin=plugin:first` and `vec=[0,1]`. This is derived-data
provenance corruption, not a demonstrated write into original Bilibili records.

Fix direction: define producer ownership explicitly. Preserve separate
producer identities, or reject conflicting producers if a single vector is the
intended contract. If replacement is supported, update provenance coherently and
retain the necessary history. A source-aware schema change must migrate existing
rows without inventing provenance for already overwritten data. Consumers that
currently flatten embeddings into one vector per entity also need an explicit
selection policy.

### R7 — P2: BUVID initialization caches a transient failure as later success

Source: [client.go:227](../../internal/biliapi/client.go#L227),
[login.go:71](../../internal/biliapi/login.go#L71).

`EnsureBuvid` uses `sync.Once`, with its error stored only in a call-local
variable. If the first fetch fails, the Once is consumed. Later calls execute
no fetch and return a fresh nil error although the required cookies are absent.

The probe returned a transient error on the first request and would return
valid cookies on the next. Two `EnsureBuvid` calls produced one HTTP request:
the first returned an error, the second returned nil, and `buvid3` remained absent.
Recovery requires another code path that explicitly fetches the cookie or a new
client; ordinary repeated initialization cannot recover by itself.

Fix direction: synchronize initialization attempts, cache successful state,
and allow bounded/backed-off retries after failure. Concurrent callers should
observe the outcome of the attempt they share. Resetting an active `sync.Once`
without synchronization would introduce another problem.

### R8 — P2: Independent release runs can regress or split the latest pointers

Source: [release.yml:11](../../.github/workflows/release.yml#L11),
[release.yml:120](../../.github/workflows/release.yml#L120),
[release.yml:161](../../.github/workflows/release.yml#L161),
[release.py:50](../../scripts/release.py#L50).

Concurrency is grouped per Git ref. Different stable tags may publish
simultaneously, and every stable version unconditionally writes the image's
`latest` tag and marks its GitHub Release latest. The published-tag guard
protects same-version immutability, not ordering between different versions.

A valid schedule is: push the older tag, push the newer tag, the newer run
finishes first, then the older run finishes. The older run still advances latest.
Because image and Release updates occur in separate jobs, their final pointers
can also disagree. Pushing tags in ascending order alone does not order completion.

This finding is based on workflow control flow, not an executed remote
publication. Fix direction: separate immutable artifact publication from a
serialized, version-aware promotion operation. Verify current promotion state
before each latest update and require an explicit intentional downgrade path.
Serialization alone does not impose a semantic version order. Validate the
out-of-order completion case with a recording registry/Release adapter.

## Engineering assessment

**Robustness is uneven across domains.** Comment/danmaku collection now has
coverage evidence and guarded state transitions, whereas dynamic/source
enumeration still uses booleans and swallowed errors. The practical target is
one completeness/error contract across collection domains, with idempotent
replay and explicit partial outcomes. Component success must not imply workflow
success automatically. R2–R4 demonstrate the cost of inconsistent contracts.

**The database has real transactional protections, with incomplete domain
ownership.** Startup migration work is transactional, ordered migrations have
checksums, and job claim generations fence stale state updates. These mechanisms
deserve credit. They do not enforce source acknowledgement, settings ownership
or embedding provenance across their callers. `Store.DB` is public, and app,
jobs, server, levels and adapters perform SQL outside store. A package directory
therefore provides less protection than the module names imply. R3/R5/R6 are
concrete consequences. Introduce narrow domain operations and transaction
boundaries gradually; do not add blanket foreign keys that prevent intentionally
retained historical or pre-archive records. The job-claim table already has a
proper cascading foreign key, so a claim that all relational integrity is absent
would be incorrect.

**Settings have memory safety without a uniform control plane.** Copy-on-write
configuration and persisted revisions are useful. YAML, environment, runtime
settings and library rows nevertheless need one documented precedence and
mutation model, and every route must honor it. The first-row default-library
convention leaks storage ordering into product semantics. Also review
operation-level snapshots: downloader policy hashing, request quality resolution
and stream selection read configuration at different points. Atomic View calls
alone do not prove one download uses one policy. That latter concern was not
reproduced in this audit and is not counted among R1–R8.

**Modularity should improve inside the current monolith.** App orchestration,
HTTP handlers, store methods and background deliveries share broad concrete
dependencies. The embedded management UI is 5,128 lines at this revision and
combines navigation, state, API calls and rendering. Size is not independently
a defect, but it enlarges the edit/conflict surface. The most useful boundaries
are source-discovery workflows, collection evidence, asset storage, settings,
projection delivery and account/quota operations. The queue execution repository
and plugin Writer interfaces show a workable direction. Splitting services or
replacing SQLite would not by itself fix any reproduced finding.

**Scale and failure isolation remain weakly established.** RebuildAll loads
the full video set and stages whole-library projections. Durable deliveries are
drained serially in batches; a long plugin execution delays later media/plugin
targets despite the plugin bus having process slots. Rebuild operations do not
accept an operation context. Completed job rows are pruned, while durable event,
delivery and collection histories need a deliberate retention/compaction story
that preserves archival evidence. These are code-level capacity concerns, not
measured throughput failures. Establish representative archive sizes, backlog-age
objectives, disk-headroom tests and cancellation/shutdown evidence before making
scale claims.

**Upgrade safety has improved; migration portability remains bounded.** Ordered
checksummed migrations, automatic upgrades, readonly checks and staged restore
are substantive. Mutable baseline/legacy repair logic still runs at startup in
addition to the ordered chain; changes there need upgrade-fixture coverage.
Private backups remain tied to the application's schema generation and contain
node/account state. The sanitized catalog and origin-record export are distinct
exchange foundations, with no complete round-trip import contract demonstrated.
Treat same-generation relocation, full private recovery and independent logical
data interchange as separate acceptance targets. Migration checksums establish
the recorded migration code identity; they do not alone attest every stored row
or physical schema invariant.

**Development discipline has a foundation, with confidence gaps in its gates.**
The shared readonly local/CI entrypoint, staged-diff checks, version policy and
pinned Actions are useful. The passing suite missed all seven demonstrated
defects. Acceptance needs adversarial workflow cases: contradictory pagination,
write failures between steps, stale settings revisions, overlapping producer
identities and transient initialization failures. The architecture document also
still mixes historical commands/schema labels with newer sections. Use current
policy as the entrypoint and label or retire conflicting historical guidance.

## Documented boundaries verified separately

**B1 — Backup manifest validity is not archival completeness.** A fixture's
indexed media file was removed before backup. Backup and restore both returned
nil; the explicit readonly Check then reported the missing video/asset. The
manifest proves that copied bytes match its entries, not that the database's
referenced content was complete before copying. The recovery guide explicitly
requires Check for that comparison. This is a documented operational precondition,
not a newly undisclosed backup defect. An optional strict/degraded-integrity
report could reduce operator error without preventing forensic backups.

**B2 — Writable linked projections do not enforce immutable originals.** A
hardlink library fixture changed an origin object's bytes through the projected
file. A same-size replacement failed explicit asset Verify, while Resolve and
RebuildAll still succeeded. The guide already requires linked consumers to be
read-only and offers copy mode for writers. This is a documented performance/
isolation tradeoff. Enforce read-only consumer access where possible and use
copy mode when consumers modify files. Do not describe digest-addressed paths
alone as filesystem-enforced immutability. An on-access full hash of every large
video is not automatically the right performance tradeoff; periodic integrity
audits and controlled write access are alternative parts of the solution.

Source for these contracts: [archive-recovery.md](../archive-recovery.md),
[backup.go](../../internal/archiveops/backup.go),
[assets.go:51](../../internal/assets/assets.go#L51),
[projection.go:79](../../internal/media/projection.go#L79).

## Verification and evidence

- `python scripts/check.py` passed on the reviewed application source: formatting,
  maintained-source build/vet/Go tests, 19 Python tooling regressions, and diff checks.
- A final shared gate rerun also passed after concurrent experiment work; that
  worktree included 20 Python tooling regressions. The concurrent acceptance
  additions were not authored as part of this review.
- Temporary Go overlays reproduced R1–R7 without editing application source.
  The default evidence runner executes seven test functions/eight leaf cases.
- R3's probe was subsequently rerun against concurrent fix `3e3cb72` and passed;
  the original failure and later successful verification are both retained.
- Two optional probes demonstrated B1/B2. With them, there are nine functions
  and ten leaf cases. Their stronger safety assertions intentionally fail on the
  reviewed revision; they are not additions to normal CI.
- Original traces are in
  `Temp/bili-independent-review-20261115-wp6udtl3/probe-output.txt` and
  `additional-probe-output.txt`; R3's later result is in
  `r3-concurrent-fix-verification.txt`. Portable templates and the runner are committed
  under [evidence/2026-11-15](evidence/2026-11-15/README.md).
- This review used temporary archives and local HTTP fixtures. No live Bilibili
  calls, production configuration/data/service operations, deployment or remote
  publication were used. Hosted CI, Docker, current native Linux/macOS runtime,
  sustained load and a full security penetration assessment were not performed.

## Suggested implementation order and acceptance

1. Fix R1–R3 first: constrain network effects, prevent false disappearance and
   prevent durable source acknowledgement after failed scheduling. Each change
   should make its negative probe pass while preserving existing archival safeguards.
2. Fix R4/R7 and extend the same completeness/retry semantics to adjacent source
   types. Test limits, repeated cursors, transient failures and restart continuation.
3. Centralize settings/library mutations for R5; explicitly settle default-library
   identity and revision semantics before UI changes. Handle legacy configurations
   without silently repointing outputs.
4. Resolve producer identity and migrate derived embedding data for R6. Existing
   misattributed vectors cannot be assigned a trustworthy producer by guesswork;
   regeneration with recorded provenance is safer.
5. Add version-aware release promotion for R8, then validate independent image/
   Release completion schedules through offline recording adapters.
6. Establish capacity, observability and recovery acceptance for the chosen local
   operating model. Measure before introducing new infrastructure. Domain-boundary
   work should remove demonstrated coupling incrementally rather than start a
   repository-wide rewrite.

This review changes documentation and review evidence only. R3's reproduced path
was fixed independently and revalidated during review. The other seven findings
remain open; they are not represented as fixed.
