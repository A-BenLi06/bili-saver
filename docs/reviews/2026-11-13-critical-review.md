# Critical review follow-up

Reviewed against local baseline `af822df`; implementation completed on 2026-11-13 (UTC+08:00). The supplied review describes several earlier code paths. This follow-up rechecked those claims, retained the existing product behavior and fixed the remaining gaps with isolated fault and integration tests.

| Concern | Result | Evidence |
| --- | --- | --- |
| Fixed administrator password | Fresh store initialization creates no usable seed password. The private vault persists random credentials before activating the identity. Recognized legacy defaults rotate; custom passwords survive. | [Bootstrap tests](../../internal/nodeauth/bootstrap_test.go), real service login/default rejection |
| Public media and private files | Guest playback remains public. Requests are limited to regular files physically within media; active configured private files, known node-file hardlinks, plugin subtrees and private staging files are excluded. Serving retains the verified open handle. | [Media boundary tests](../../internal/server/media_security_test.go), real anonymous Range and hardlink checks |
| Migration version/partial DDL | Schema v22 is enforced, with ordered checksums and future-version refusal. Legacy repair and all version changes commit in one transaction. | [Migration fault injection](../../internal/store/migration_atomic_test.go), fresh/repeated startup and offline check |
| Incomplete collection looks refreshed | v21 persists each attempt/component and raw-snapshot links. Eligibility and reconciliation acknowledgement are distinct. Unsupported component freshness and unfinished-round completion are rejected. Metadata and its stats sample commit together; validated freshness, completion state and outbox events commit together. | [Store fault tests](../../internal/store/collection_runs_test.go), [mock API collection tests](../../internal/collector/collection_run_test.go), [history API tests](../../internal/server/collection_audit_test.go) |
| Recovery, duplicate work and state writes | Existing atomic enqueue/full-backlog recovery are retained. v22 conditionally claims work and advances a durable generation. Progress/requeue/terminal writes require that generation, and stale ready entries skip execution. | [Concurrent claim tests](../../internal/store/job_claims_test.go), [duplicate ready entry test](../../internal/jobs/claim_test.go), [5000+ recovery test](../../internal/jobs/recovery_volume_test.go), actual restart recovery |
| Plugins report success without output | Existing protocol-error propagation is retained and tested against exit-code-zero failures. A newly found Events/events serialization mismatch is fixed, restoring real disk-loaded durable subscriptions. Registry reload is transactional and retains its last valid snapshot on failure. | [Disk manifest, replay, protocol and reload tests](../../internal/plugin/boundary_test.go), [legacy casing test](../../internal/store/delivery_test.go) |
| Plugin permissions/environment | Manifests strictly validate identity/fields; a minimal interpreter/OS environment replaces blanket inheritance. Extra variables require explicit pass_env/env. Documentation distinguishes the derived-write protocol from OS permissions. | [Environment and manifest tests](../../internal/plugin/boundary_test.go), [execution policy](../../internal/plugin/environment.go) |
| Concrete dependencies and direct DB access | Critical migration, observation, reconciliation, round finalization, job execution and registry mutation have dedicated storage operations. The queue execution dependency is a narrow repository interface. Central composition and broader Store/DB exposure still exist. | [Schema executor](../../internal/store/migration_runner.go), [job repository/manager](../../internal/jobs/jobs.go), [collection transaction boundary](../../internal/store/collection_runs.go) |

Successful origin observations are retained when later stages fail. Collection history explains the failed/partial attempt; the whole archive is not rolled back and original comments/danmaku are not deleted. LastSyncAt represents a metadata observation, not proof that every component succeeded. Complete and intentional incremental comment scopes remain distinct, and degraded danmaku never authorizes disappearance reconciliation or a completed refresh.

The plugin subscription fix applies to newly enqueued events, accepting canonical and legacy manifest JSON. Historical events without recorded plugin targets are retained, but are not retroactively sent to plugins based on today's subscriptions. Successful append ops deduplicate by delivery and output position; external API calls and changed plugin code still require plugin-level idempotency.

## Verification

All commands below passed on Windows for the maintained source scopes:

```powershell
go build ./internal/... ./cmd/...
go vet ./internal/... ./cmd/...
go test -count=1 ./internal/...
go test -race -count=1 -timeout 10m ./internal/...
gofmt -l internal cmd  # no output
git diff --check
```

Six readonly, CGO-free builds passed: Windows/Linux/macOS, each amd64 and arm64. Linux/macOS binaries were cross-compiled, not executed natively during this follow-up. Builds target Temp explicitly; the production executable was not overwritten.

An actual temporary Windows service verified anonymous Range playback, denial of configured cookie/YAML and credential hardlink exposure, random bootstrap login and legacy-password rejection, active-writer exclusion, repeated v22 startup/checksum stability, persisted job claims, interrupted collection recovery and offline database checking. Fixtures include a synthetic interrupted job/attempt in the temporary database; they are not production observations. QA scripts, binaries and results are under `%TEMP%/bili-critical-review-20261113/`.

The current CI already includes Windows/Linux build/vet/tests, Linux race detection, packaging and a container smoke workflow. Hosted CI and Docker were not run from this session. These checks do not establish million-record capacity, months-long stability or a complete hostile-plugin security audit.

## Upgrade and operational limits

Stop the old service and follow [archive recovery guidance](../archive-recovery.md) before the first upgraded startup. Versioned upgrades are automatic and idempotent; no manual SQL migration is required. Private credentials remain outside content exports. Plugins needing provider/proxy/runtime variables must declare their required `pass_env` entries or explicit `env` values, while preserving secrets outside committed manifests.

The archive remains a single-process SQLite application with bounded workers and at-least-once recovery. Claim generations do not provide distributed leases or general exactly-once execution. Process plugins remain trusted local programs with the service user's filesystem access; environment filtering is not a sandbox. File-identity exclusion protects known active private files, not arbitrary copies produced by trusted local code. Guest media is deliberately separate from console ownership and should be deployed with that access policy understood.

No production archive, configuration, credentials or running service was migrated, read for testing or restarted. Unrelated pre-existing documentation/scratch changes were left outside the commits. Further broad dependency encapsulation, native platform/runtime matrices and sustained load validation remain engineering work; they are not claimed complete by this follow-up.
