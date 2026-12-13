# InstaBox Control Center v1.0.2

A portable Windows x64 desktop application for managing multiple InstaBox workspaces, real VPS inventory, lifecycle operations, SSH aliases, runtime/cooldown information, scheduling, encrypted migration backups and fleet diagnostics.

## Release status

**v1.0.2 visual-alignment maintenance release.** The full Go unit-test suite, static analysis, Windows x64 GUI build, PE verification and Windows core test-binary cross-compilation pass. Race checks pass for the non-cryptographic packages and the portable-backup passphrase-validation test; the full race suite was not completed because the PBKDF2-intensive encrypted-backup tests exceeded the available execution window. The final release still requires the Windows acceptance checks in `docs/RELEASE_ACCEPTANCE.md`, including live provider API/SSH checks and the 72-hour soak test. Do not interpret a successful cross-compile as proof of live account connectivity.

## Architecture

- Go 1.23+
- Native Windows Win32/GDI desktop UI (not Gio, WebView, Electron or a browser shell)
- Windows x64, `CGO_ENABLED=0`
- SQLite persistence through the existing Windows system SQLite integration
- Direct per-workspace InstaBox API clients; no global InstaBox CLI authentication dependency
- Windows Credential Manager for API credentials
- OpenSSH config and certificate integration
- Ed25519 signed update-manifest verification
- AES-256-GCM encrypted migration backup
- No third-party Go module dependencies

## Main features

- Multiple independent InstaBox workspaces and account-isolated inventory/actions.
- Real provider inventory only; no generated/demo VPS records in the live fleet.
- Pause/resume through the provider operation workflow, provider-state verification and recovery without blind POST replay.
- Live lifecycle controls are enabled on every GUI launch and after restore. Manual pause/resume actions still require confirmation; interrupted operations are reconciled read-only and are never replayed automatically.
- Global automation pause, one-time/daily/weekly scheduling, timezone-aware previews and missed-run handling.
- Provider-reported cooldown countdowns and configurable pre-expiry notifications; the app does not fabricate cooldowns or bypass provider limits.
- SSH aliases, certificate renewal, local OpenSSH diagnostics and one-shot terminal launch.
- Fleet health, workspace health, VPS groups/tags/favorites and saved views.
- Redacted diagnostics export; API keys, private keys and certificate contents are excluded.
- Signed update-manifest verification and downloaded-artifact SHA-256 verification. The update manifest URL is user-configurable; no release-hosting service is bundled.
- Encrypted full migration backup/restore, preserving workspace credentials and SSH keys while regenerating short-lived SSH certificates.
- Windows startup and start-minimized settings, high-contrast theme detection, keyboard navigation, responsive sidebar and DPI-aware sizing.

## Build on Windows

Install Go 1.23 or newer. No Rust, Cargo, Visual Studio, C++ Build Tools, Node.js or Python is required for this pure-Go build.

```powershell
cd path\to\InstaBox_Control_Center
powershell -ExecutionPolicy Bypass -File .\scripts\build-release.ps1
```

The build creates:

- `dist\InstaBoxControlCenter_v1.0.2.exe`
- `dist\InstaBoxControlCenter.exe` (same build, stable filename)
- `dist\InstaBoxControlCenter_v1.0.2.exe.sha256`
- `dist\instabox-control-center.ico` and `.png`

Run `scripts\verify-package.ps1` to verify the PE header and x64 machine type.

## Run tests

```powershell
go test ./...
go vet ./...
```

Race checks completed for `internal/core`, `internal/diagnostics`, `internal/sshconfig`, `internal/sshdiag`, `internal/startup`, `internal/update` and the portable-backup passphrase-validation test. The full race run, including PBKDF2-intensive encrypted-backup round-trip tests, exceeded the available execution window and is not claimed as passed.

## First launch safety

1. Add each InstaBox workspace with its own API key.
2. Confirm that inventory contains only provider-returned machines.
3. Live lifecycle controls are enabled automatically on each launch; the header shows **LIVE WRITES ENABLED**.
4. Manual pause/resume still requires a confirmation dialog and a freshly verified provider state.
5. Interrupted operations are reconciled read-only and are never replayed automatically. Saved schedules may execute only at their configured time after normal precondition checks; global automation can be paused independently.
6. Test one SSH alias and one encrypted backup/restore before relying on the application for operations or OS migration.

## Signed update channel

The application embeds `internal/update/update-ed25519-public.pem`. The corresponding private signing key is not included in this source archive or executable. `cmd/signmanifest` signs release manifests; see `docs/UPDATE_SIGNING.md`. Keep the private signing key offline and never commit it to source control or include it in an application release.

## Data and migration

The application data directory is under the current Windows user's Local AppData. Use **Settings → Full migration backup** before reinstalling Windows. Store the `.ibccbackup` file and its passphrase separately. The backup is encrypted and includes API credentials and user SSH identities; short-lived SSH certificates are intentionally not migrated.

## Known external acceptance requirements

- Run the EXE on supported Windows 11 builds and confirm startup, tray, DPI, high-contrast and keyboard behavior.
- Verify live inventory, pause/resume, cooldown fields, metrics and SSH certificate issuance against each of the user's real workspaces.
- Verify `ssh <alias>` after a real pause/resume and certificate refresh.
- Export and restore an encrypted backup on a clean Windows profile.
- Complete the 72-hour monitoring/soak test and record resource use.
- Configure and host an HTTPS update manifest signed by the private key corresponding to the embedded public key.
- Authenticode signing and an optional Windows background service/Named Pipe IPC are not included in this build.

See `docs/USER_GUIDE_V1.0.2.md`, `docs/PRODUCT_REQUIREMENTS_v1.0.2.md`, `docs/V1.0.2_IMPLEMENTATION_STATUS.md`, `docs/UI_STYLE_AUDIT_v1.0.2.md` and `docs/RELEASE_ACCEPTANCE.md`.
