# InstaBox Control Center v0.7.0

Windows 11 x64 native desktop application for managing multiple InstaBox workspaces. Built with Go 1.23, native Win32/GDI UI and Windows' bundled SQLite API. No external runtime is required to run the EXE.

## v0.7.0 changes

- Direct account-scoped SSH certificate issuance through `POST /v1/machines/{id}/connections`; no InstaBox CLI or global CLI login is used.
- Independent Ed25519 SSH key pair per workspace. Private keys stay in the user's `.ssh` directory; only paths and certificate expiry are stored in the app database.
- OpenSSH alias config and `@cert-authority` known_hosts entries are managed in marked blocks; unrelated user entries are preserved.
- Automatic certificate refresh after a verified resume uses the correct account API key.
- Persistent daily and weekly pause/resume schedules with IANA time zones, next-run display and missed-run skip policy.
- DST policy: first occurrence on fall-back days; skip nonexistent wall-clock times on spring-forward days.

## Existing capabilities

- Independent multi-account API credentials stored in Windows Credential Manager.
- Real provider inventory only; no demo VPS records.
- Pause/resume operation queue, idempotency, provider operation tracking and final-state verification.
- Per-VPS runtime tracking with uncertainty gaps, runtime reports and CSV export.
- Provider-reported resource metrics through `GET /v1/machines/{id}/metrics`, shown in the VPS Metrics page (schema is handled flexibly).
- Workspace usage and quota summary through `GET /v1/usage`, with per-account API-key isolation.
- SSH alias management, system tray, desktop notifications, dark/light theme, DPI-aware scaling and SQLite backup/restore.

## Upgrade safety and release provenance

On first launch, v0.7.0 creates a one-time SQLite backup of an existing local database before the application can write the upgraded state. The backup is stored beside the active database under `%LOCALAPPDATA%\InstaBoxControlCenterGo`; API keys are not part of the SQLite database because they remain in Windows Credential Manager.

The v0.6.0 executable was available in this project conversation without its matching source archive. This v0.7.0 candidate was rebuilt from the available v0.5.1 source archive and re-implements the direct account-scoped SSH certificate flow against the current documented API. Keep v0.6.0 as a rollback copy until live account, SSH and lifecycle acceptance tests pass on your Windows machine.

## Build on Windows

Install Go 1.23+ and run:

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\build-native.ps1
```

No C compiler, Visual Studio, Node.js, Rust or external database server is needed. Windows OpenSSH Client is required only for SSH key generation and `ssh <alias>`.

## SSH requirements

- The selected workspace API key needs `machines:write` (includes machine read and SSH).
- Windows OpenSSH Client must be installed (`ssh.exe` and `ssh-keygen.exe`).
- The app requests short-lived SSH certificates directly from InstaBox for the selected machine and account.
- Each workspace has a distinct local Ed25519 key pair.
- The app writes only its own marked entries to `%USERPROFILE%\.ssh\config` and `known_hosts`.

## Scheduling safety

Schedules are for ordinary, user-authorized operational windows. Do not use recurring pause/resume actions, pings or other artificial activity to bypass InstaBox automatic idle suspension, plan limits or maximum-runtime restrictions. Missed runs are skipped by default.

## Known validation limits

Automated unit tests and Windows cross-compilation are run in the build environment. Actual Windows GUI rendering, OpenSSH key permissions, live SSH certificate issuance, live provider metrics and real scheduled lifecycle execution must be validated on a Windows machine with an authorized test workspace.
