# Final cycle evidence

`r20-gate.txt` is the full shared gate including Go race checks. The common
period journeys and current expanded journeys pass. `r20-fault-summary.json`
records the exact shared fault commands: nine expected failing baseline test
functions versus fourteen passing candidate functions. Baseline extra test files
are instrumentation only; baseline production source is the detached 2424d1f
worktree. Its expected fault failures do not belong to the candidate's green gate.

`r20-resource-*.txt` retains all five alternating period/candidate warm fixed-input
samples; the JSON summary retains medians, ranges and threshold decisions.
Fixture input hashes are in ../r13/r13-fixed-input.json. Complete prepared fixture
bytes, original raw artifacts and source.zip/report/inventory for every final
journey run remain at `%TEMP%/bili-experiments-20261115`, specifically
r20-final-journeys and r20-period-common. The source archive includes maintained
source/fixtures, not runtime archive contents or generated credentials.

No result establishes remote-service availability, peak memory, p95, cold-cache
speed, production benefit, OS power-loss tolerance or novice comprehension.
