# Round 1 — Can the archive trust a completed observation?

Baseline [bdc5870](../2026-12-26-functional-review.md) on local Windows, 2026-12-26. The review uses temporary SQLite databases, local HTTP fixtures and production collection and scheduling code. No live account or production archive was involved. P1 indicates potential silent loss of coverage, incorrect disappearance or loss of access to currently archived content. P2 indicates a consequential state or workflow inconsistency.

## Results

Seven unexpected outcomes and four passing controls repeated twice. Six distinct findings are new relative to the initial review. One outcome extends F1. The samples below measure behavior under controlled input, not the frequency of these inputs on Bilibili.

| ID | Observations | What would close the issue |
| --- | --- | --- |
| D01 · P1 | **An empty interior danmaku segment can hide later messages.** A 1,080-second part initially returned one message in each of three six-minute intervals. On resync, only the second interval emptied. [The segment loop](../../../internal/collector/danmaku.go#L81) stopped before requesting the third, reported complete coverage and marked two messages deleted. One was still available. | Cover every duration-backed interval even after an empty one. Keep the third message visible. If coverage cannot be established, withhold reconciliation and freshness for that CID. |
| D02 · P1 | **Two unrelated comment gaps confirm each other.** The authenticated fixture began with 120 comments. Three pages of 20 returned IDs 1–60 in the first audit and 61–120 in the second. No ID was absent twice, yet the second audit marked 60 deleted. [The guard](../../../internal/store/ops_comments.go#L104) counts consecutive anomalous rounds at video level. It does not compare missing IDs. | Persist the candidate identities or require an identical missing set, as the [danmaku guard](../../../internal/store/observations.go#L54) does. Preserve the positive control where the same 60 disappear in both rounds. Never reconcile partial or anonymous scans. |
| D03 · P1 | **Short follow-list pages can falsely signal unfollows.** With three archived shows, the upstream returned one item and total 3. [The collector](../../../internal/collector/space_dynamics.go#L255) passed full coverage to reconciliation and marked the other two gone. The same page with total 1 was a valid end. This is a separate endpoint from F2. | Establish completion separately for each follow type. Reject contradictory totals, stalled pagination and unconfirmed page limits before reconciling. Retain observed items. |
| D04 · P1 | **Missing page metadata replaces the last usable part list.** After a working P1, a response without pages or a top-level CID raised a warning but [published an empty list](../../../internal/collector/collector.go#L207). The file remained on disk, yet ListPages returned zero and VideoFilesPresent became false. | Preserve the prior valid projection and page count when identity is unknown. Record the failed observation and retry. Keep valid single-part fallback working. |
| D05 · P2 | **A replacement CID inherits the old download indicator.** P1 changed from CID 222 to 333. The new CID was active, but downloaded remained true and local_path pointed at the old file, while VideoFilesPresent was false. [Metadata copy](../../../internal/collector/collector.go#L184) and [page publication](../../../internal/store/assets.go#L79) happen separately. This occurs without cleanup, unlike F5. | Derive the current download state and first path from all current CIDs when the projection changes. Retain old bytes and history, and preserve the unchanged-CID control. |
| D06 · P2 | **A failed once-only stop can strand a watched source.** After successful child insertion, a forced database error on the watch update returned a handler failure. The prior [timestamp write](../../../internal/app/app.go#L503) had already committed. After the fault was removed the source was watched but [excluded from automatic scheduling](../../../internal/store/ops_misc.go#L228) even at +24 hours. Manual retry remains possible. | Commit the once-only acknowledgement atomically. A failed transition should remain automatically retryable without duplicate child work. The existing child-enqueue failure control did stay due. |

**Additional evidence for F1.** Even a contradictory *first* page with no results and more pages advertised leaves watch true but advances last_sync_at. The scheduler returns no due source after a day. The maintained [empty-source test](../../../internal/app/empty_source_test.go) checks watch only. Add a due-source assertion for the first page and the previously reproduced later-page case. This is counted once under the original F1.

## Reproduction

Run from the repository root with the Go version in go.mod and PowerShell 7. The [runner](replay.ps1) applies [collector](r1-collector.go.txt) and [app](r1-app.go.txt) test overlays for a single command. It does not write into the source packages. An assertion failure on the reviewed baseline is expected. Inspect the named tests rather than treating any nonzero exit as reproduction.

```powershell
$env:PATH = (Join-Path $env:USERPROFILE '.local/go/bin') + [IO.Path]::PathSeparator + $env:PATH
$env:GOPROXY = 'https://goproxy.cn,direct'
pwsh -NoProfile -File docs/reviews/2026-12-26-deep/replay.ps1 -Round 1 -Repeat 2
python scripts/check.py
```

The case counts use leaf tests only. For example, the same-set and disjoint-set comment checks are two cases. The parent test adds no case. No physical removal of comments or danmaku was observed in these automatic reconciliation checks.
