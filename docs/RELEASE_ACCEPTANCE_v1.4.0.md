# v1.4.0 Release Acceptance Checklist

## Automated build and regression
- [x] `go test ./...` passes.
- [x] `go vet -unsafeptr=false ./...` passes.
- [x] Race tests for core, SSH diagnostics/config and metrics parsing pass.
- [x] Windows x64 GUI build succeeds with CGO disabled.
- [x] Windows x64 core test-binary cross-compilation succeeds.
- [x] Executable has a valid PE header and AMD64 machine type.
- [x] SHA-256 sidecar matches the versioned executable.
- [x] No new third-party Go dependency or committed signing private key.

## Automation Center
- [x] Built-in templates expose weekday start/stop and daily start/stop presets.
- [x] Template use creates a saved schedule only and requires preview/confirmation.
- [x] Global automation pause remains persistent and blocks new scheduled dispatches.
- [x] Per-schedule pause prevents dispatch without deleting the saved definition.
- [x] Resume of a recurring schedule computes the next future occurrence and does not replay missed runs.
- [x] Expired one-time schedule resumed after due time is closed as missed.
- [x] Cancelled/paused schedules do not reserve a conflict slot; resume rechecks conflicts.
- [x] Duplicate/opposing schedules are blocked for same-machine overlapping wall-clock occurrences, including daily/weekly overlap.
- [x] Conflict checks are enforced in the core engine, not only in UI code.
- [x] Dispatching tasks cannot be paused/cancelled while dispatch validation is in progress.

## Execution history and recovery
- [x] Scheduled task ID is persisted in lifecycle operation records and correlated audit events.
- [x] Task run count, missed count, last attempt, last completion result and last error are persisted.
- [x] Automation History is searchable and newest-first.
- [x] CSV export includes only timestamp, task ID, machine, action and result.
- [x] Startup records schedule recovery and never replays interrupted one-time dispatches.
- [x] Interrupted provider operations are reconciled read-only; no lifecycle POST is replayed.
- [x] Missed schedules are skipped after the 30-second dispatch grace period; no catch-up burst is generated.

## Existing regression gates
- [ ] Live provider account isolation and provider-only inventory.
- [ ] Manual pause/resume confirmation and fresh provider-state validation.
- [ ] Scheduled action behavior under real cooldown, stale-state, rate-limit and pending-operation conditions.
- [ ] Global/per-schedule pause race verification on Windows.
- [ ] Provider-authoritative runtime/cooldown and one-shot SSH reconnect behavior.
- [ ] Encrypted backup export, wrong-passphrase rejection and clean-profile restore with schedules/history.
- [ ] Windows startup, tray, notifications, themes, high contrast and DPI scaling.
- [ ] Signed update manifest and artifact verification.
- [ ] 72-hour resource and reliability soak.

## External acceptance still required
- [ ] Windows 11 visual/keyboard testing at 100%, 125%, 150% and 200% DPI.
- [ ] Live InstaBox scheduled pause/resume tests on a disposable test VPS.
- [ ] Verify a due Resume is blocked by provider cooldown and is not retried automatically.
- [ ] Verify global/per-schedule pause prevents dispatch before submission and does not cancel an already submitted operation.
- [ ] Clean-profile encrypted backup restore and verify schedules/history.
- [ ] 72-hour soak with CPU/RAM/API/recovery measurements.

Do not call the release production-certified until the Windows and live-provider checks are recorded.
