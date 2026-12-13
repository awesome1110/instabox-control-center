# InstaBox Control Center v0.8.0

Windows 11 x64 native desktop application for managing multiple InstaBox workspaces. Built with Go 1.23, native Win32/GDI UI and Windows bundled SQLite API. No external runtime is required to run the EXE.

## v0.8.0 changes — provider runtime cooldown manager

- Reads provider-reported `cooldownUntil` and optional `maxRunMinutes` / `runStartedAt` fields from machine inventory and machine details.
- Recognizes HTTP `409 machine_cooldown`, including `cooldownUntil` and `retryAfterSeconds` / `Retry-After` values.
- Shows a live cooldown countdown, provider expiry time, cooldown-start and cooldown-end notifications, and an activity-history record.
- Blocks manual Resume API submissions while a provider-reported cooldown is active.
- Adds a one-shot **Arm auto-connect for next cooldown** option per VPS. When a real provider cooldown expires, the app refreshes that workspace's short-lived SSH certificate and opens one `ssh <alias>` terminal attempt.
- Auto-connect is user-armed, one-shot, and must be re-armed for a later cooldown. It does not call the Resume API, send pings, create artificial activity, or retry in a loop.
- If provider cooldown metadata is not available, the app does not invent a cooldown duration. It waits for provider `cooldownUntil` or a `machine_cooldown` response.
- The 120-minute Free-plan figure is an initial run cap, not a fixed timer. InstaBox's current plan documentation says the cap can grow with actual use up to 480 minutes; the provider-reported expiry is authoritative.

## Existing capabilities retained

- Independent multi-account API credentials stored in Windows Credential Manager.
- Real provider inventory only; no demo VPS records.
- Pause/resume operation queue, idempotency, provider operation tracking and final-state verification.
- Per-VPS runtime tracking with uncertainty gaps, runtime reports and CSV export.
- Provider-reported resource metrics and workspace usage.
- Direct account-scoped SSH certificate issuance, per-workspace Ed25519 keys, SSH aliases and host-CA trust.
- Persistent one-time/daily/weekly operational schedules with IANA time zones and DST handling.
- System tray, desktop notifications, dark/light theme, DPI-aware scaling and SQLite backup/restore.

## Upgrade safety and release provenance

On first launch, v0.8.0 creates a one-time SQLite online backup before writing the upgraded application state. The backup is stored beside the active database under `%LOCALAPPDATA%\InstaBoxControlCenterGo`. API keys are not in SQLite; they remain in Windows Credential Manager.

This release builds on the v0.7.0 source baseline. The v0.6.0 executable should be retained as a rollback copy until live cooldown detection, SSH reconnect and lifecycle acceptance tests pass on your Windows machine.

## Build on Windows

Install Go 1.23+ and run:

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\build-native.ps1
```

No C compiler, Visual Studio, Node.js, Rust or external database server is needed. Windows OpenSSH Client is required only for SSH key generation and `ssh <alias>`.

## Cooldown and automatic reconnect behavior

- The app uses provider `cooldownUntil` when returned. If a Resume request receives `409 machine_cooldown`, it also uses the provider's explicit `retryAfterSeconds`, `Retry-After`, or `cooldownUntil`.
- Countdown is not estimated from a hard-coded 120-minute allowance or from third-party cooldown ranges.
- The one-shot auto-connect option waits until the provider-reported cooldown expires, refreshes the SSH certificate with the correct workspace API key, and launches one SSH terminal. It does not send `POST /resume`. The SSH connection is a real user-requested connection; whether it wakes the machine is controlled by InstaBox.
- The user must re-arm the option for a later cooldown. No repeated retries or artificial keepalive activity are generated.
- Do not use recurring pause/resume actions, pings or other artificial activity to bypass InstaBox idle suspension, plan limits or maximum-runtime restrictions.

## Known validation limits

Automated core/SSH tests, race tests, static analysis and Windows x64 cross-compilation are run in the build environment. Actual Windows GUI rendering, Windows OpenSSH key permissions, live `cooldownUntil` response shape, real 409 cooldown handling, certificate issuance after cooldown and SSH connection against the user's live workspace require Windows-side acceptance testing.
