# Round 2 — Can files be located, reused and recovered reliably?

The application source was unchanged from round 1. All inputs were synthetic and confined to temporary directories. Six distinct issues were reproduced. Nine unexpected outcomes and seven controls were each observed twice in the Go replay. The additional CLI test independently checked D07 with real video bytes.

## D07 · P1 — Rebuild can remove the last usable copy

A movie library in copy mode held an independent MP4. The video remained marked downloaded and eligible for the library. Only source file availability changed. The [CLI test](copy_recovery.py) used FFmpeg to generate a silent one-second clip and invoked export-nfo twice in fresh workspaces. The source was renamed inside the fixture to simulate unavailability, so the test retained its bytes.

| Source on second rebuild | Original published bytes | Published result | Exit code |
| --- | ---: | ---: | ---: |
| Available | 43,441 | 43,441, identical | 0 |
| Missing | 43,441 | File removed | 0 |
| Zero bytes | 43,441 | 0 bytes | 0 |

[Movie generation](../../../internal/media/media.go#L421) treats a failed stat as an ordinary skip. The [publication step](../../../internal/media/projection.go#L195) then removes unchanged owned files omitted from the staged set. A zero-byte regular file is eligible for publication. The Go fixture confirmed no library errors in either case. A manual edit to the destination produced a conflict and was preserved.

**Immediate precaution.** If originals are unavailable or suspect, keep independent copies outside managed output roots before rebuilding. [Automatic media deliveries](../../../internal/app/delivery.go#L45) can also request a full rebuild. No production file was inspected or changed here.

**Acceptance.** Distinguish a deliberate library exclusion from an unavailable or invalid expected input. Preserve last known good outputs on input failure, record an actionable error, and retry after recovery. Continue removing stale owned files on legitimate rename or policy changes. Ensure the CLI communicates incomplete rebuilds.

## Other reproduced behavior

| ID | Evidence | What would close the issue |
| --- | --- | --- |
| D08 · P1 | **A damaged asset can be acknowledged as a fresh download.** After importing an object, changing its bytes without changing length failed [asset verification](../../../internal/assets/assets.go#L74). Repeating DownloadVideo still returned success, set downloaded and emitted one completion event. [The reuse branch](../../../internal/downloader/downloader.go#L303) checks size only. | Never acknowledge known damaged bytes as a successful download. Verify suspect cached content before reuse, preserve healthy idempotence, and test recovery with an unavailable upstream. |
| D09 · P2 | **Offline check can report zero issues for a missing current part.** A downloaded two-part video lacked P2 in a legacy layout, or its current second CID had no file. Both yielded zero issues despite VideoFilesPresent returning false. The same missing file with an asset row correctly produced one issue. [Check](../../../internal/archiveops/check.go#L106) walks recorded paths and asset rows. | Also verify all current parts of videos marked downloaded, with explicit BVID, page and CID diagnostics. Exclude intentionally metadata-only videos and retired CIDs. |
| D10 · P2 | **Restore depends on the destination folder name.** Restoring the same backup to an ordinary directory passed. With a folder named media, the file and asset lookups failed. A folder named raw broke snapshot lookup. The copied video and gzip matched the originals in all three destinations. [Path normalization](../../../internal/archivepath/path.go#L25) strips a matching root basename from a portable key. | Resolve valid archive-relative keys before historical prefix handling. Test restore, reopen and check with directory names matching archive subtrees. Use an unambiguous destination name in the meantime. |
| D11 · P2 | **Switching back to a previously downloaded quality can leave playback on the other variant.** Two valid assets shared a CID but had distinct policy hashes. Selecting the older policy again set local_path to that asset. [PartLocalPath](../../../internal/store/assets.go#L103) still returned the more recently inserted asset, the path used by [playback](../../../internal/adapter/teriteri/adapter.go#L298) and library generation. | Persist or deterministically select the intended per-CID variant. Replaying A after B should make download state, playback and export agree without transferring valid bytes again. |
| D12 · P2 | **Show layout omits downloaded extra parts.** Both source parts were present. Movie layout exported two MP4 files and show layout exported one, with no errors. Only [movie layout](../../../internal/media/media.go#L449) invokes the extras helper. [Show generation](../../../internal/media/media.go#L687) stops after the main episode. | Expose all downloaded parts and their matching subtitles in show layout with stable names, or make the limitation explicit. This affects the media library view, not the archived P2 bytes. |

D07 concerns managed output when the source remains eligible. D08 concerns reuse in the downloader. D09 concerns offline diagnostics. None of these requires the explicit cleanup operation in the earlier F5 case. D10 demonstrates a lookup error after successful copying, without evidence of byte loss during restore.

## Reproduction

Run from the repository root with PowerShell 7, the project Go toolchain, Python and FFmpeg on PATH. The [archive](r2-archiveops.go.txt), [download](r2-downloader.go.txt) and [media](r2-media.go.txt) tests use temporary fixtures. The two review commands return nonzero for the named failures on the reviewed source. The maintained gate passed separately.

```powershell
$env:PATH = (Join-Path $env:USERPROFILE '.local/go/bin') + [IO.Path]::PathSeparator + $env:PATH
$env:GOPROXY = 'https://goproxy.cn,direct'
$work = New-Item -ItemType Directory -Path (Join-Path $env:TEMP ([guid]::NewGuid().ToString()))
$evidence = 'docs/reviews/2026-12-26-deep'
go build -mod=readonly -o "$work/bili-saver.exe" ./cmd/bili-saver
pwsh -NoProfile -File "$evidence/replay.ps1" -Round 2 -Repeat 2
python -B -X utf8 "$evidence/copy_recovery.py" "$work/bili-saver.exe"
python scripts/check.py
```
