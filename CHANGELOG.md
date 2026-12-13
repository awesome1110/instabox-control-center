# Changelog

## v0.7.0 — Advanced monitoring and automation

- Replaced the InstaBox CLI dependency for SSH alias generation and certificate refresh with the direct, account-scoped `POST /v1/machines/{id}/connections` API.
- Creates one Ed25519 key pair per workspace and stores only file paths in application state.
- Writes provider-issued SSH user certificates and managed host-CA trust entries; preserves unrelated OpenSSH config and known_hosts entries.
- Refreshes certificates after verified resumes using the correct workspace API key.
- Added persistent daily and weekly pause/resume schedules with IANA time-zone support.
- Added a VPS Metrics page backed by read-only `GET /v1/machines/{id}/metrics` requests, with flexible numeric-field display for provider telemetry.
- Added Workspace Usage page backed by `GET /v1/usage` for machine, snapshot and storage limits.
- Explicit DST policy: choose the first occurrence on fall-back days; skip nonexistent local times during spring-forward gaps.
- Missed schedule runs are skipped after the existing 30-second grace period; the next recurrence is calculated and persisted.
- Added schedule time, time-zone and weekday inputs to the Scheduled Tasks page.
- Added explicit warning that automation must not bypass provider idle suspension or maximum-runtime limits.

## v0.5.1 baseline retained
- Multi-account API clients, lifecycle operation queue, runtime accounting, SSH aliases, tray mode, notifications, backup/restore and native DPI-aware Win32 UI.
