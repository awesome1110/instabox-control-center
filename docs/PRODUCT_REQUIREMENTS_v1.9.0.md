# Product Requirements — v1.9.0 Backup & Restore Center

This addendum extends v1.8.0 and preserves all earlier product requirements and safeguards.

## 1. Local database backup policy
- Add an opt-in automatic database snapshot policy. It is disabled by default.
- Support intervals of 6, 12, 24 and 48 hours; default interval is 24 hours.
- Support retention of 3, 7, 14 or 30 automatic snapshots; default retention is 7.
- Persist policy atomically in a separate local settings file with restrictive file permissions. The policy contains no passphrase, API key or SSH key material.
- Automatic snapshots run only while Control Center is running (including the system tray); they do not install a Windows scheduled task or run while the application is fully exited.
- If an application restart occurs after a scheduled time was missed, create at most one snapshot after launch; never produce catch-up bursts.
- On failure, persist a bounded error and retry no sooner than one hour later.

## 2. Snapshot integrity and catalog
- Create database snapshots through SQLite's online backup API into a temporary file.
- Run SQLite `quick_check` and validate the `app_state` payload before promoting the temporary file to a timestamped backup.
- Failed or incomplete snapshots must not appear as successful catalog entries. Incomplete hidden temp files from a previous interrupted process are cleaned at startup after the single-instance data-directory lock is held.
- Catalog only recognized application-managed SQLite backup names. Do not treat encrypted `.ibccbackup` files as database snapshots.
- Retention may delete only `auto-backup-*.sqlite3` files. Manual database backups and pre-restore/migration safety copies must never be pruned by the automatic retention policy.
- Provide user-initiated verification of the newest database snapshot. Verification is read-only and does not restore it.

## 3. Restore safety
- Restore newest local database snapshot only after explicit confirmation.
- Create and verify a pre-restore database safety snapshot before restore.
- Reuse the engine's existing restore guards: reject active lifecycle operations and invalid state payloads.
- Do not replay interrupted lifecycle operations. Provider state is reconciled after restore.
- Database-only snapshots do not include API credentials or SSH private keys; explain this clearly in the UI. Full encrypted migration backup remains the required path for OS migration and credential portability.

## 4. Safety and non-goals
- No provider API requests are made by automatic database backups, integrity verification or local restore catalog.
- No lifecycle action, SSH reconnect or metrics polling is triggered by backup tasks.
- Never persist the full migration backup passphrase to enable automatic encrypted backups.
- No automatic restore, automatic executable replacement or silent application update. Signed update verification and manual artifact installation remain unchanged.

## 5. Compatibility and release gates
- Preserve multi-workspace isolation, live-write startup authorization, manual confirmation, provider-authoritative runtime/cooldown, non-replayed lifecycle operations, 24-hour SSH certificate requests, foreground-only metrics polling, automation, Fleet Intelligence, diagnostics v2, signed updates and encrypted migration backups. Encrypted full migration backup also preserves the automatic database-backup enabled/interval/retention policy; old backups without these optional fields default to automatic backups off.
- Tests cover policy validation/persistence, due-time boundaries, failure retry, atomic snapshot promotion, catalog filtering, retention scope and SQLite header preflight.
- Require `go test ./...`, `go vet -unsafeptr=false ./...`, Windows x64 build, PE AMD64 verification, SHA-256 verification and critical Windows test-binary compilation. Run race tests where supported and report incomplete runs honestly.
- Windows visual/DPI/keyboard QA, live Windows SQLite integrity verification, encrypted migration restore and 72-hour stability remain external acceptance gates.
