# InstaBox Control Center v0.9.2

Windows 11 x64 native desktop application for managing multiple InstaBox workspaces. Built with Go 1.23, native Win32/GDI UI and Windows bundled SQLite API. No external runtime is required to run the EXE.

## v0.9.2 changes — reliability and recovery

- Lifecycle requests now persist an explicit submission boundary before the provider POST. On restart, a request known not to have been submitted may safely continue after a fresh provider-state validation.
- Requests whose submission outcome is ambiguous are reconciled read-only. The app checks the provider machine state and, when available, the provider operation ID/status. It never automatically resends an ambiguous pause/resume POST.
- Legacy v0.9.1 pending operations have no submission-phase marker, so they are treated conservatively as ambiguous and reconciled without replay.
- The Operations page now uses **Check status** for read-only reconciliation and provides a separately confirmed **Close as not applied** action. That action succeeds only after a fresh provider read confirms the original source state and no active/provider operation ID.
- HTTP 429 responses create a persistent per-workspace rate-limit window. Structured retry metadata and `Retry-After` are honored; a throttled workspace is held back without blocking unrelated workspaces.
- Full backup export verifies the encrypted temporary file, validates the decrypted bundle and compares it with the source snapshot before replacing an existing backup. The promoted file is authenticated again before the previous backup is removed.
- Full backup import shows a verified restore preview and creates both a full encrypted safety backup and a SQLite safety copy before applying the import.

## v0.9.1 changes — Windows startup integration

- Adds Settings → Windows startup with a per-user Run registry entry under `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`.
- Supports optional start-minimized behavior using the existing system tray (`--tray`).
- Requires no administrator privileges and removes only this app's registry value when disabled.
- Starting at sign-in never enables live VPS writes; live control remains session-scoped and off by default.
- Includes startup preferences in encrypted full migration backups and reapplies them during restore using the current executable path.
- If the EXE is moved after enabling startup, turn the setting off and on again so Windows receives the new path.

## v0.9.0 changes — encrypted full migration backup

- Adds a single encrypted `.ibccbackup` file for moving the complete app setup to a new Windows installation.
- Includes all real account and VPS records, runtime/session history, operation history, schedules, theme, polling interval, display scale, notification preference, Windows startup and start-minimized preferences, SSH aliases, API keys and account-scoped SSH private/public key pairs.
- Uses PBKDF2-HMAC-SHA256 key derivation (600,000 rounds) and AES-256-GCM authenticated encryption. The backup is encrypted before it is written to disk.
- Import restores API keys to the new Windows Credential Manager, restores SSH private keys under the new user profile, marks provider machine state uncertain until a fresh sync, regenerates SSH certificates/aliases using each account's own API key, and reapplies the Windows startup preference for the current EXE path.
- Short-lived SSH certificates and unrelated personal OpenSSH config entries are not included; certificates are reissued and only InstaBox-managed alias blocks are rebuilt.
- Export refuses to create a purported full backup if an account API key or an SSH private key required by a saved alias is missing.
- Passphrases must be at least 12 characters. Keep the backup file and passphrase separately; losing the passphrase makes the backup unrecoverable.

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

On first launch, the app creates a one-time SQLite online backup before writing upgraded application state. The backup is stored beside the active database under `%LOCALAPPDATA%\InstaBoxControlCenterGo`. API keys are not in SQLite; they remain in Windows Credential Manager.

This release continues the v0.9.1 source baseline and preserves its multi-account, SSH, runtime, cooldown, automation, startup and migration features. Keep the last known-good executable as a rollback copy until live lifecycle recovery, rate-limit behavior and backup import are accepted on your Windows machine.

## Full migration backup

Open Settings → Windows startup to enable **Run at Windows startup** and optionally **Start minimized**. This is a per-user Windows setting and requires no administrator permission. Startup never enables live VPS writes. If you move the EXE after enabling startup, turn the setting off and on again.

Open Settings → Full migration backup. Enter a passphrase of at least 12 characters and confirm it, then choose **Export full encrypted backup**. On a new Windows installation, install/run the application, open the same page, enter the passphrase, and choose **Import full encrypted backup**. The import creates a safety database backup first. After import, accounts reconnect and actual VPS states are re-synchronized; SSH certificates are short-lived and are regenerated through the direct account-scoped API.

The backup contains API keys and SSH private keys, so treat it like a password vault. Store it on encrypted storage and keep the passphrase separately. The app does not export your unrelated personal SSH keys or unmanaged OpenSSH config entries. The previous database-only backup buttons remain available for local rollback but do not contain secrets; use the full migration backup for OS reinstall.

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

Automated core/SSH/backup tests, selected race tests, static analysis and Windows x64 cross-compilation are run in the build environment. Actual Windows GUI rendering, Windows Credential Manager/startup behavior, live operation recovery, provider 429 response behavior, backup restore on a clean Windows profile, Windows OpenSSH key permissions, live `cooldownUntil` response shape, real 409 cooldown handling, certificate issuance after cooldown and SSH connection against the user's live workspace require Windows-side acceptance testing.
