# Acceptance and experiment evidence

The engineering gate establishes correctness; a retained experiment also needs
an outcome that improves on its frozen baseline. See the
[20-round cycle](cycle-2026-11-15.md) for hypotheses, guardrails, decisions,
counterexamples and fixed-input measurements. Rejected candidates are not wins.

Run the local behavioral journeys in PowerShell 7:

```powershell
$evidence = Join-Path $env:TEMP ('bili-acceptance-' + [guid]::NewGuid().ToString('N'))
python scripts/acceptance.py --output $evidence
```

The output directory must be new and outside the repository. Each named test
must actually finish successfully; missing, skipped and failed tests fail the
run. `report.json` records exact commands, revision, dirty status, toolchain,
scope and excluded ambient product overrides. `source.zip` and its SHA-256
inventory preserve the actual maintained source, including dirty inputs. The
raw `.jsonl` files retain Go test events. Extract the ZIP to an empty temporary
directory and run the report's commands there to reproduce the candidate.
Dependencies still require the recorded Go toolchain/module cache or network.

The four core journeys cover add/queue/collection/results, visible failure and
HTTP retry, settings persistence, and backup/new-directory recovery. A separate
full-App reopen check verifies desired versus effective settings and restart
notices. Local HTTP fixtures replace upstream services. Multi-P/CID history,
long retained comments, deliberately missing media and backlog recovery have
small, typical and stress fixture tiers. None of these exercises real account
login, remote Bilibili availability, OS power loss or novice comprehension.

For the fixed-workload backup allocation experiment:

```powershell
$env:BILI_SAVER_BENCHMARK_ROOT = Join-Path $env:TEMP 'bili-backup-fixed-input'
go test -mod=readonly ./internal/archiveops -run '^$' -bench '^BenchmarkPrivateBackupFiles$' -benchtime=2x -count=1 -benchmem
```

Use one prepared input directory for both revisions; the optional benchmark
root is test-only and is never a runtime configuration setting. Verify its file
hashes before/after each run. Alternate revisions and retain every observation.
The experiment's accepted result concerns allocated bytes per backup on warm
synthetic small-file inputs; it does not establish peak RSS, cold-cache latency,
tail latency or production throughput. Test-suite elapsed values include fixture
setup and are not product benchmarks.

Keep production deployment/observation separate. Preserve unrelated working
changes, use isolated archives, freeze thresholds before measuring, run the
shared gate and relevant failure/race checks, then record a timestamped root
walkthrough and commit each verified change. A schema/code rollback never
substitutes for a data recovery plan.
