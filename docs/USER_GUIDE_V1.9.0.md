# User Guide — v1.9.0 Backup & Restore Center

## Backup Manager
Open **Backup manager** from the sidebar. The page lists recognized local SQLite snapshots and shows their type, timestamp and size. Use **Refresh list** to rescan the application data directory.

## Automatic database snapshots
Automatic snapshots are disabled by default. Enable them to schedule local database-only snapshots while InstaBox Control Center is running, including when minimized or in the system tray. They do not run while the application is fully exited.

Choose an interval of 6, 12, 24 or 48 hours and retain 3, 7, 14 or 30 automatic copies. The first scheduled snapshot is due one full interval after enabling. If the app was closed when a scheduled time passed, one snapshot is created after the next launch; missed intervals are not replayed as a burst. A failed snapshot is retried no sooner than one hour later.

Automatic snapshots use SQLite's online backup API. Before a snapshot is listed as successful, the application runs SQLite `quick_check` and validates the saved application-state payload. Hidden incomplete temporary files left by a prior interrupted process are cleaned at the next startup. Retention removes only older `auto-backup-*.sqlite3` files. Manual and safety snapshots are not deleted by automatic retention.

## Verify and restore
- **Create snapshot now** creates a database-only snapshot immediately, even if automatic backups are disabled.
- **Verify newest** runs a read-only SQLite integrity check and validates the application state payload. It does not restore or modify the active database.
- **Restore newest** requires confirmation and creates a verified pre-restore safety snapshot first. Restore is rejected if the engine reports active lifecycle operations or invalid saved state. After restore, provider state is reconciled; interrupted operations are never replayed.

## Important: database-only vs encrypted migration backup
Automatic and database-only snapshots contain the local application database, but not API credentials stored in Windows Credential Manager or SSH private keys stored separately. They are useful for local database recovery on the same Windows profile. For OS reinstallation, moving to another PC or preserving credentials and SSH identities, use **Settings → Export full encrypted backup**. The encrypted migration file also carries the automatic database-backup enabled/interval/retention policy. Keep its passphrase separately; the application never stores that passphrase to enable automatic encrypted backups.

## Privacy and provider behavior
Backup policy, catalog, snapshot creation, verification and restore are local operations. They do not call the InstaBox API, change VPS lifecycle state, refresh SSH certificates or poll VPS metrics.
