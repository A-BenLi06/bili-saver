# Changelog

Pending changes are collected under Unreleased. Official releases use the Git
tag version without the leading `v`; move their notes to a dated heading when
preparing a release. Earlier release history is not inferred from source-code
version literals. See [the release policy](CONTRIBUTING.md#versions-and-release-names).

## [Unreleased]

### Added

- Choose whether to save no avatars, video uploader avatars only, or uploader and commenter avatars. Existing files are retained.

- Journey evidence now includes a reconstructable maintained-source snapshot,
  content inventory and toolchain/environment identity.
- Repeatable core journeys now exercise real HTTP add/collection and failure/retry,
  full-App settings reopen and tiered multi-part/history/backlog recovery.

- A configurable local journey acceptance runner retaining raw test events,
  revision/environment metadata and explicit coverage limits.
- Development, version naming and release conventions for future contributions.
- A shared readonly development gate used by local development and Linux/Windows CI.
- Official stable/alpha/beta/rc tag validation and checks that refuse to replace
  published releases while retaining unpublished draft retries.

### Changed

- Unstamped CLI builds display a development version and available Git revision,
  instead of an old release literal. Injected release versions keep their format.

### Fixed

- Offline relocation refuses destinations overlapping the original archive,
  including nested directories.
- Private backups preserve literal nested plugin resource paths, including media folders.
- Restored node safety settings survive persisted runtime overrides; legacy
  data-only copies keep automatic downloads and media output disabled.
- Backup refuses destinations inside configured external plugin directories.
- Offline archive checks report foreign-key damage without repairing original data.
- Recovery manifests reject trailing garbage or multiple JSON documents.
- Source enumeration now surfaces child enqueue and completion-write failures,
  retaining once-only sources for retry when required jobs were not scheduled.

- Offline check/backup/restore reject malformed or negative schema markers
  consistently with application startup instead of coercing them with SQL CAST.

### Performance

- Private backup/restore reuse operation-owned copy and SHA-256 workspace.
  Fixed warm 10/100/500-file backup experiments reduced allocated bytes by
  93.6%-97.6%; this is allocation volume, not a peak-memory or production-speed claim.
