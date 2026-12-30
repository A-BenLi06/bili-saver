# Changelog

Pending changes are collected under Unreleased. Official releases use the Git
tag version without the leading `v`; move their notes to a dated heading when
preparing a release. Earlier release history is not inferred from source-code
version literals. See [the release policy](CONTRIBUTING.md#versions-and-release-names).

## [Unreleased]

## [0.1.0] - 2026-12-30

### Installation and upgrade

- For Linux servers and NAS, download `compose.yaml` into an empty directory
  and run `docker compose up -d`. The versioned GHCR image includes FFmpeg
  for amd64 and arm64. The console listens on the host loopback interface
  at port 8080. Keep the entire `./data` directory across upgrades.
- For Windows, Linux or macOS, verify the selected amd64 or arm64 archive
  against `checksums.txt`, extract it, copy `config.example.yaml` to
  `config.yaml`, install FFmpeg and run `bili-saver -config config.yaml serve`.
  Initial credentials live in the archive's private `credentials.json`.
- Stop the existing service and make a verified backup of its configuration
  and full archive before upgrade. Retain the old executable or image.
  For rollback, restore the pre-upgrade backup with the previous version.
- The console defaults to administrators only. Re-enable multi-user access
  (alpha) in System settings to resume personal subscriptions and queued
  requests. Existing accounts and files are retained.
- HEVC now has its own opt-in. If you previously enabled AV1 to allow HEVC,
  enable `download.allow_hevc` explicitly. Disabled 4K and quality ceilings
  are enforced. Resolve incompatible quality selections before saving.

### Highlights

- Archive Bilibili videos, playlists and subscriptions, with retained comments,
  danmaku, subtitles and metadata. View per-part files and playback options.
- A guided first run, one-time or periodic collection, inherited download
  preferences and live job feedback simplify individual administration.
- Media libraries and the separate optional playback frontend remain supported.
  The core image does not bundle that frontend.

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
