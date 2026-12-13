# Changelog

## v0.9.2 — Reliability, operation recovery and backup integrity

- Adds durable lifecycle submission-boundary markers so restart recovery can distinguish a provably unsubmitted queue item from an ambiguous request.
- On startup, automatically reconciles interrupted operations using read-only provider machine/operation queries. It never blindly replays a lifecycle POST after a crash or timeout.
- For ambiguous legacy v0.9.1 records without submission-phase metadata, defaults to conservative read-only reconciliation.
- Adds an explicit **Check status** action and a guarded **Close as not applied** action that requires a fresh provider read confirming the original source state and no provider operation ID.
- Adds account-scoped HTTP 429 rate-limit state, honors provider `Retry-After`/structured retry values, and prevents writes or manual sync for only the affected workspace while leaving other workspaces available.
- Adds a restore preview with backup version, timestamp, account/VPS/SSH/schedule/operation counts, file size and authentication/validation status.
- Verifies the encrypted backup temporary file, validates its full contents, compares the decrypted snapshot with the export, and re-verifies the promoted file before removing the previous known-good backup.
- Creates both an encrypted full safety backup and a SQLite safety copy before importing a migration backup; aborts import if either safety copy cannot be verified.
- Adds regression tests for legacy ambiguous-operation recovery, no lifecycle POST replay, per-workspace rate-limit isolation and preservation of the last known-good encrypted backup.

## v0.9.1 — Windows startup integration

- Adds Settings → Windows startup using the current Windows user's `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` registry key.
- Adds optional start-minimized behavior using the existing system tray and `--tray` startup argument.
- Requires no administrator privileges; disabling the option removes only the application's own Run value.
- Startup launches the app in monitoring mode only. It does not enable live lifecycle writes or bypass per-operation confirmation.
- Includes both startup preferences in encrypted full migration backups and reapplies them on restore.
- Adds tests for Windows Run command quoting, tray argument selection, executable path matching and backup round-tripping.

## v0.9.0 — Encrypted full migration backup

- Adds a single encrypted `.ibccbackup` file for moving the complete app setup to a new Windows installation.
- Includes real account and VPS records, runtime/session history, operation history, schedules, UI settings, SSH aliases, API keys and account-scoped SSH private/public key pairs.
- Uses PBKDF2-HMAC-SHA256 key derivation (600,000 rounds) and AES-256-GCM authenticated encryption.
- Import restores API keys to the new Windows Credential Manager, restores SSH private keys under the new user profile, marks provider machine state uncertain until a fresh sync, and regenerates short-lived SSH certificates/aliases using each account's own API key.
- Short-lived SSH certificates and unrelated personal OpenSSH config entries are not included.
- Passphrases must be at least 12 characters. Keep the backup file and passphrase separately.
