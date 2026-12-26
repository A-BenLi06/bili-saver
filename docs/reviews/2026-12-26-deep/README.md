# Functional review follow-up · 2026-12-26

**Protect managed copies first.** On the local build, rebuilding a copy-mode movie library with an unavailable original removed the existing MP4. A zero-byte original replaced the good copy with an empty file. Both operations returned success. Before rebuilding, preserve verified independent copies outside managed library roots and confirm that originals are readable. Automatic rebuilds can also reach this path. [D07 includes an executable reproduction](round-2.md).

The three rounds extend the [initial review](../2026-12-26-functional-review.md) with **21 distinct findings**. The same application code was used throughout, starting at bdc5870 with product source at b28c3a2. This review adds documentation and opt-in reproductions only. All findings remain open on the reviewed source.

| Round | New findings | Passing controls | Unexpected outcomes | Main question |
| --- | ---: | ---: | ---: | --- |
| [1 · Collection and scheduling](round-1.md) | 6 | 4 | 7 | Can the archive prove an item disappeared? |
| [2 · Media and recovery](round-2.md) | 6 | 7 | 9 | Does the retained file remain valid and reachable? |
| [3 · User workflows, plugins and CLI](round-3.md) | 9 | 11 | 14 | Did the requested work actually finish? |
| **Total per replay** | **21** | **22** | **30** | **52 distinct Go cases** |

Counts refer to leaf cases. For example, three plugins acknowledging an outage count as one finding. One additional input in round 1 extends F1 and adds no new issue. The three separate FFmpeg and binary checks for D07 are excluded from the Go counts. These targeted cases do not estimate failure rates in real archives.

## Suggested repair order

1. **Preserve valid bytes and current access.** Address D07 and D08 first. Ensure failed inputs cannot replace healthy published media and damaged cached files cannot be acknowledged as successful downloads. Include missing-part checks, the current file key and policy selection in the recovery tests for D04, D05, D09–D12 and D15.
2. **Require adequate evidence before recording disappearance.** Cover sparse danmaku, different missing comment IDs across rounds and inconsistent follow totals in D01–D03. Recheck F1 and F2 alongside these cases. The false disappearance fixtures observed visibility flags, with no physical deletion of their comment or danmaku rows.
3. **Make source completion and download requests recoverable.** Test scheduler and CLI outcomes against the same expected membership, due state and download intent. Include one-time scans, subscriber retries and release of daily capacity in D06, D13, D14, D16, D17, D19 and D20.
4. **Keep failed or pending work visible.** Verify that provider errors remain retryable and short CLI runs process or report pending plugin work in D18 and D21. Keep the content-quality and search issues from the first review separate.

By severity, nine P1 findings can lose access, omit requested content or falsely mark it gone. Eleven P2 findings concern incorrect state, recovery or integration. One P3 finding concerns misleading user feedback.

## Verification and limits

The maintained gate passed after rounds 1 and 2. The full gate with the race detector passed during round 3. The [supplemental runner](replay.ps1) overlays tests on maintained packages for one invocation and deliberately asserts the desired behavior. It returns nonzero on the reviewed code. Check the named failures in each report. No review test is installed into the default suite.

```powershell
$env:PATH = (Join-Path $env:USERPROFILE '.local/go/bin') + [IO.Path]::PathSeparator + $env:PATH
$env:GOPROXY = 'https://goproxy.cn,direct'
python scripts/check.py --race
foreach ($round in 1,2,3) {
    pwsh -NoProfile -File docs/reviews/2026-12-26-deep/replay.ps1 -Round $round -Repeat 2 -Race
}
```

Host reported Windows NT 10.0.26300.0, PowerShell 7.7.0, Go 1.27.1 windows/amd64 and Python 3.14.5. The race runs require a C compiler. The final race-enabled replays gave consistent results across two executions each for rounds 1 and 2 and three for round 3. Each report includes its local reproduction instructions. The work used temporary archives, synthetic responses and local processes. Live Bilibili behavior, external AI providers, production archives, browser rendering, Docker, Windows 10 22H2 and other operating systems were outside these three rounds. No remote changes were fetched, merged or published.
