# Round 3 — Does completion mean the user received the requested result?

This round follows a retry through the HTTP handler and worker, checks the subscriber, request, quota and file rows, runs three real Python plugins against a local model substitute, and calls the command handlers with a local Bilibili substitute. All data is synthetic. The nine findings below refer to independent workflow decisions. A test of the same decision in two paths or three plugins counts as one issue.

## Personal downloads

| ID | Reproduction and impact | Acceptance criteria |
| --- | --- | --- |
| D13 · P2 | **Administrator retry can complete without retrying the download.** A fixture reached its fifth failure, then a local file became available. The [job retry route](../../../internal/server/admin.go#L1563) returned HTTP 200 and a new job ID. The real worker marked it done. The request remained failed, with job ID 0 and no reservation. [The handler](../../../internal/app/user_downloads.go#L22) correctly skips an unbound job, but generic retry only copies the payload. The [console](../../../internal/server/static/index.html#L3484) offers this action on failed jobs. | Use request-aware retry, or direct operators to the personal retry action. Preserve stale-job protection. A deliberate personal retry without an existing file correctly created a new bound job and one reservation. |
| D14 · P1 | **A retried subscription scan silently misses a new automatic download.** A previously synced personal favorites source discovered a new video. A temporary database failure interrupted request insertion after [membership was saved](../../../internal/app/user_downloads.go#L73). On retry the source sync succeeded and queued a metadata archive. Membership now existed, so no download request was created. The initial-scan control recovered. | Commit first membership and download intent together, or record an unfinished intent that survives a retry. Preserve the exclusion of historical items during migration. Replay should create exactly one request. |
| D15 · P2 | **Recovery can publish a file path that does not exist.** The final part had been imported into content-addressed storage, with the video path still blank. Both [queue preparation](../../../internal/store/personal.go#L187) and [worker replay](../../../internal/app/user_downloads.go#L51) marked the request done, set downloaded, and wrote a guessed legacy path. The [part resolver](../../../internal/store/assets.go#L103) located the real file in media/objects. The two legacy controls passed. | Persist the verified current first-part key and validate all parts before acknowledging completion. Reusing existing files should consume no quota and produce no duplicate side effects. The fixture retained its bytes and part lookup still worked. |
| D16 · P2 | **Another failed download cancels an unrelated retry delay.** Two different videos were running for one user. The first failure scheduled a 120-second delay. The second [released a slot](../../../internal/store/personal.go#L301), resetting the first deadline to zero. PendingUserDownloads immediately returned the first video. A second user failing left the deadline intact. | Distinguish waiting for quota from waiting after a transfer error. Only quota waiters should wake on release. Preserve the five-attempt budget and backoff during a shared outage. |
| D17 · P3 | **The console can blame quota when another download is in progress.** A second user with limit 2, used 0 and reserved 0 requested the same BV as an active user. The [response](../../../internal/server/personal.go#L75) was waiting_quota, which the [UI](../../../internal/server/static/index.html#L2678) displays as a quota wait. A zero-limit control correctly produced that message. | Return the actual wait reason or a neutral queued state. Do not disclose another subscriber's identity. Shared download deduplication should remain in place. |

## Plugins and CLI

### D18 · P2 — Model service outages are recorded as successful deliveries

An early control had a loopback connection reset on Windows. The final fixture reads the entire provider request before replying. Three consecutive race-enabled runs produced the same results. The fixture copied the bundled scripts unchanged, pointed temporary manifests at a loopback provider and used the local Python executable. Each event reached its endpoint once. A caption file was supplied for the summary plugin. Counts come from the database after dispatch.

| Plugin | Output rows on HTTP 200 | Output rows on HTTP 503 | Audit and delivery on 503 |
| --- | ---: | ---: | --- |
| [ai-search](../../../plugins/ai-search/embed.py#L21) | 1 embedding | 0 | OK, done, 0 failed attempts |
| [ai-summary](../../../plugins/ai-summary/summarize.py#L25) | 1 summary | 0 | OK, done, 0 failed attempts |
| [ai-tagger](../../../plugins/ai-tagger/tagger.py#L23) | 3 tag links | 0 | OK, done, 0 failed attempts |

The processes log the error and return normally. [The plugin audit](../../../internal/plugin/bus.go#L547) records success and [the durable delivery](../../../internal/store/delivery.go#L74) leaves the retry queue. These results concern failure propagation independently of the earlier F11–F15 content and search findings.

**Acceptance.** Signal a retryable provider error through a nonzero process result. Keep intentional no-input skips distinguishable. Verify one failed audit and a pending delivery, then recovery with one logical result and no duplicate rows.

### D19 · P1 — CLI sync can omit the subscriber's library and download request

A watched personal favorites source with automatic downloads enabled returned one new BV. [runSync](../../../cmd/bili-saver/main.go#L289) archived the video globally and updated the sync timestamp. UserHasVideo returned false, ListUserVideoSources returned zero rows, and the request was missing. The [scheduled path](../../../internal/app/app.go#L416) explicitly attaches membership and evaluates the user's download policy. This case required no injected error.

**Acceptance.** Share personal membership and request handling between the CLI and scheduler. If a command intentionally excludes personal sources, skip them explicitly and leave their progress untouched. A user must be able to find their newly synchronized item.

### D20 · P1 — CLI once-only synchronization acknowledges a failed scan and repeats a successful one

The list response was complete and contained exactly one item. A metadata error left zero video records. The [command still advanced the source timestamp](../../../cmd/bili-saver/main.go#L310), left watch enabled and yielded no [automatic retry](../../../internal/store/ops_misc.go#L228) a day later. With a successful item, watch also stayed enabled. Two consecutive CLI syncs emitted two archive events for that once-only item. An interval source stayed eligible as expected. D06 involved a failed database write in a different handler. This CLI path does not attempt the once-only transition at all.

**Acceptance.** A failed item must remain recoverable through a durable retry or a still-due source. Stop watching a successful once-only source. A second sync must leave its archive event count unchanged.

### D21 · P2 — A short CLI run can leave ready plugin events unprocessed

A temporary process plugin subscribed to video.archived. An ordinary [add](../../../cmd/bili-saver/main.go#L283) ran it once. With 32 earlier ready media deliveries, the new event stayed pending with zero plugin runs. The [single drain](../../../internal/app/delivery.go#L35) selects at most 32 deliveries. The sync command never calls it and left even a lone event pending. In both cases one extra drain ran the plugin successfully. The event remained durable and can recover when a service runs.

**Acceptance.** Both commands should process their ready work through a bounded loop or report clearly what remains pending. Do not spin on deferred failures. Cover a full pre-existing batch, one new event, an unavailable plugin and a later successful retry.

## Reproduction

Run from the repository root using Go, Python and PowerShell 7. The [application](r3-app.go.txt), [store](r3-store.go.txt) and [CLI](r3-cli.go.txt) overlays use the existing local test helpers and temporary roots. The CLI fixture invokes the real command functions within Go tests. It does not launch a production server. The runner is expected to return nonzero on this baseline for the named findings.

```powershell
$env:PATH = (Join-Path $env:USERPROFILE '.local/go/bin') + [IO.Path]::PathSeparator + $env:PATH
$env:GOPROXY = 'https://goproxy.cn,direct'
pwsh -NoProfile -File docs/reviews/2026-12-26-deep/replay.ps1 -Round 3 -Repeat 3 -Race
python scripts/check.py --race
```
