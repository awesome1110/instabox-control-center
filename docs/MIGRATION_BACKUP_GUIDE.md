# Full migration backup and restore

## What the file contains

The encrypted `.ibccbackup` file contains the app's real account/workspace records, API keys, VPS metadata and settings, runtime sessions, operation history, schedules, SSH aliases, account-scoped OpenSSH private/public key pairs, theme, polling interval, display scale, notification preference, Windows startup enabled state and start-minimized preference.

SSH user certificates (requested for 24 hours) are intentionally not included. On import, the application reissues them for 24 hours through the correct workspace API key and rebuilds only InstaBox-managed SSH config/host-CA entries. Unrelated personal SSH keys and unmanaged OpenSSH config entries are not copied.

## Export before reinstalling Windows

1. Run a compatible InstaBox Control Center release.
2. Open **Settings → Full migration backup**.
3. Enter a passphrase of at least 12 characters and confirm it.
4. Choose **Export full encrypted backup** and save the `.ibccbackup` file to an external or otherwise safe location.
5. Keep the passphrase separately from the backup file.

The app refuses to create a full backup if an account API key is unavailable or a saved SSH alias is missing its account-scoped private key. Reconnect that account or repair its SSH alias first.

## Restore after reinstalling Windows

1. Install/run the same or a newer compatible InstaBox Control Center release.
2. Open **Settings → Full migration backup**.
3. Enter the backup passphrase and choose **Import full encrypted backup**.
4. Confirm the import. The app first creates a safety backup of the current local database.
5. The app restores account keys to Windows Credential Manager, restores SSH key pairs under the current user's `.ssh` directory, reissues certificates/rebuilds managed SSH aliases for enabled accounts, and reapplies the Windows startup preference using the new executable path.
6. Wait for fresh provider inventory synchronization before using lifecycle controls. Imported provider states are deliberately marked uncertain until verified.
7. Re-enable live writes for the current session if needed. That authorization is never carried over from a backup. Re-arm any one-shot cooldown auto-connect preference manually.

## Security

The complete payload is compressed and encrypted using AES-256-GCM. A 256-bit key is derived from the passphrase using PBKDF2-HMAC-SHA256 with 600,000 iterations and a random salt. The backup includes API keys and SSH private keys; treat it like a password vault.

Use a strong passphrase (12+ characters, preferably a unique long passphrase), store the file on encrypted storage, and keep the passphrase separately. If the passphrase is lost, the backup cannot be decrypted. The app does not upload the backup or its contents.

The file format is versioned. Import rejects unsupported schema versions, wrong passphrases, corrupted ciphertext and invalid account/key references.
