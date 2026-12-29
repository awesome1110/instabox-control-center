# InstaBox Control Center v2.1.3

A portable Windows x64 desktop application for managing multiple InstaBox workspaces, provider-backed VPS inventory, lifecycle operations, SSH aliases, runtime/cooldown information, scheduling, encrypted migration backups, fleet diagnostics and on-demand resource monitoring.

## Release status

**v2.1.3 Correct Active VNC Output Resolution.** Fixes the remaining mismatch where v2.1.2 enlarged the X root framebuffer but did not select the active Xvnc output mode. Control Center now selects the requested mode on the connected VNC output (normally `VNC-0` on display `:1`) and verifies that output's active dimensions. The local viewer header displays the reported/verified resolution and any resize warning. Existing remote-link renewal, full-screen/windowed switching, SSH certificate renewal, backup/restore and VPS lifecycle safeguards remain intact.

The resolution fix selects the active Xvnc RandR output mode and verifies that output. It no longer treats `xrandr --fb` or the root framebuffer size as proof that the remote display itself changed.

Remote desktop uses InstaBox's documented desktop-start, desktop-stream and machine-exec APIs. It does not install another VNC server, expose a public VNC port, or send workspace API keys to the browser. Desktop control URLs are bearer credentials held in memory only and renewed five minutes before expiry. Desktop dimensions are stored with machine state. Because InstaBox's desktop-start call leaves an already-running desktop unchanged, Control Center applies the requested mode to the connected Xvnc output on display `:1` using `xrandr --output OUTPUT --mode WIDTHxHEIGHT --pos 0x0`. It verifies the active mode from the connected output line rather than trusting the root framebuffer size. This does not restart the VPS or stop the desktop session. If the display refuses the change or the mode is unavailable, the app reports the actual/reported size and reason while keeping the viewer usable.

Managed SSH aliases retain their local alias name and account-specific key pair. Their provider-issued 24-hour certificate is automatically refreshed when two hours or less remain, provided the VPS is freshly verified RUNNING and the workspace is available. The managed OpenSSH block and host CA trust are rewritten with the new provider response. No Windows scheduled task or background service is installed.

`go test ./...`, `go vet -unsafeptr=false ./...`, targeted race tests for core/desktopviewer and Windows x64 cross-build passed in the build environment. Windows visual/DPI/browser testing, live InstaBox desktop and SSH renewal acceptance, encrypted migration restore and the 72-hour soak remain external gates. Do not interpret a successful cross-build as proof of live account connectivity.


## v2.1.2 Live Desktop Resolution Correction

- Applies requested dimensions to the running Xvnc display through the machine exec API and verifies actual framebuffer geometry.
- Reports resize failures and actual dimensions without restarting the VPS.

## v2.1.1 Remote Desktop Connection & Display Mode Fixes

- Accepts InstaBox desktop stream response envelopes and URL/expiry field variants while retaining HTTPS, host, user-info and expiry validation.
- Supports RFC3339 and Unix timestamp expiry formats; permits valid HTTPS URLs containing fragments.
- Reports specific validation errors without exposing provider bearer URLs.
- Opens Edge/Chrome app mode as a resizable window instead of forcing full screen at launch.
- Adds an in-viewer toggle between windowed and full-screen modes without changing the iframe, provider link or VPS state.
- Adds Escape/F11/Alt+Enter handling when keyboard focus is in the viewer wrapper.

## v2.1.0 Remote Desktop & Automatic Credential Renewal

- Added a Remote desktop page for real provider-backed VPSs, with per-machine preset/custom dimensions (800–2560 × 600–1600) persisted in machine state and migration backups.
- Starts InstaBox's managed desktop through the documented `/desktop` endpoint and creates an interactive 24-hour `/desktop/stream` link.
- Opens a loopback-only viewer wrapper in Edge/Chrome app mode, with an in-page window/full-screen mode toggle and iframe reconnect behavior.
- Automatically renews desktop stream links five minutes before expiry and reloads the iframe when the new bearer URL is ready; provider Retry-After is respected.
- Provider desktop URLs are kept in memory only, never logged or persisted, and the workspace API key is never sent to the browser.
- Closing the viewer or exiting normally revokes provider desktop links without stopping or pausing the VPS.
- Added automatic SSH certificate renewal within two hours of expiry for fresh, verified RUNNING machines with configured aliases; the alias and key remain unchanged while the certificate, SSH config and host CA trust are refreshed.
- No automatic lifecycle actions, public VNC port, separate VNC server, background service or Windows scheduled task.
- Documented provider limitation: repeated desktop-start calls leave an already-running desktop unchanged; selected dimensions apply on fresh desktop initialization.

## v2.0.0 Secure Application Update Manager

- Check Ed25519-signed HTTPS release manifests using the pinned application public key.
- Download newer release artifacts directly to the local `updates` staging folder.
- Stream downloads with a 128 MiB hard limit, HTTPS-only redirects and optional signed byte-length validation.
- Verify the signed SHA-256 and Windows PE32+/AMD64 format before same-directory atomic promotion.
- Reuse an existing staged file only after re-verifying its hash and architecture.
- Show download progress, verified staging status and an action to open the staging folder.
- Keep installation manual: no silent replacement, self-updater service, scheduled task or background updater.
- Require an encrypted migration backup before manual installation; existing application data remains separate from the executable.

## v1.9.0 Backup & Restore Center

- Opt-in automatic local SQLite snapshots with 6/12/24/48-hour intervals and 3/7/14/30-copy retention.
- Snapshots run while the application is running (including minimized or in the system tray); no Windows scheduled task is installed.
- Temporary-file creation, SQLite integrity check, app-state validation and atomic promotion.
- Local catalog, verify-newest and restore-newest with a verified pre-restore safety copy.
- Retention prunes only automatic snapshots; manual and safety copies are preserved.
- Database-only backups exclude API credentials and SSH private keys; full encrypted migration backup remains manual.
- Backup operations are local-only and do not call the provider or change VPS lifecycle state.

## v1.8.0 Operation Queue

- Status filters for All, Needs review, Active, Failed and Completed with counts derived from the local operation snapshot.
- Dedicated local search across VPS name, action, state, provider error and next-step guidance; Ctrl+F focuses the queue search.
- Provider error categories include cooldown, workspace rate limit, authentication, permission/scope, conflict, missing VPS, validation, network uncertainty and provider service errors.
- Active operations pending for five minutes or longer are highlighted for read-only inspection.
- Check status is only shown for states supported by read-only reconciliation. Terminal failures do not show a misleading Check status button.
- No new provider polling, automatic lifecycle retry, telemetry persistence or database schema migration.

## Architecture

- Go 1.23+
- Native Windows Win32/GDI desktop UI (not Electron or a browser shell); the optional remote desktop viewer launches an isolated loopback wrapper in the installed browser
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
- Actionable dashboard with fleet KPIs, stale/cooldown/pending/SSH readiness, workspace sync freshness, quick actions and machine attention.
- VPS search, lifecycle-state filters, favorites/cooldown/stale/pending/SSH-ready quick filters, groups, tags and saved views.
- Pause/resume through the provider operation workflow, provider-state verification and recovery without blind POST replay.
- Live lifecycle controls enabled on every GUI launch and after restore; manual pause/resume remains confirmation-gated.
- Automation Center with reusable schedule presets, custom one-time/daily/weekly scheduling, per-schedule pause/resume/cancel, conflict detection, timezone-aware previews, task-correlated execution history and redacted CSV export.
- Provider-reported cooldown countdowns and configurable pre-expiry notifications; the app does not fabricate cooldowns or bypass provider limits.
- SSH connection center with alias inventory, local key/certificate checks, a requested 24-hour provider certificate lifetime, a two-hour expiry warning window, local diagnostics, a one-shot non-interactive SSH handshake test, automatic pre-expiry certificate renewal, managed alias refresh and terminal launch.
- Remote desktop manager with configurable per-VPS desktop dimensions, resizable window/full-screen browser viewer, 24-hour interactive stream links, automatic link renewal, loopback-only viewer delivery and explicit link revocation.
- VPS Metrics monitor with 1h/24h spline charts, 30-second visible-page refresh, CPU and memory plotting, conditional Network/Disk I/O plotting, local resource trend insights, bounded informational threshold estimates and provider-sample CSV export.
- Metrics polling runs only while the Metrics page is active, the app is the visible foreground window and the VPS state is RUNNING; in-flight reads are canceled on focus/page loss, minimize or tray hide.
- Fleet health and Fleet Intelligence with explainable readiness scores, operational findings, workspace reports, tracked-runtime comparisons and privacy-safe CSV export.
- Configurable CPU/memory alerts (default 85%/90%) evaluated only by the visible foreground Metrics monitor for a RUNNING VPS; two consecutive provider samples required.
- Diagnostics & updates includes a user-initiated local preflight report for writable data storage, persistence status, workspace/VPS references, automation consistency, aged pending operations and OpenSSH readiness.
- Diagnostics v2 anonymizes workspace/machine labels, fingerprints operation identifiers and redacts common tokens, emails, credential-bearing URLs and PEM material; review before sharing.
- Signed update-manifest verification, bounded HTTPS update downloads, SHA-256 and Windows x64 PE verification, atomic staging and manual installer handoff.
- Encrypted full migration backup/restore, preserving workspace credentials, SSH keys, display/startup preferences and automatic database-backup policy while regenerating short-lived SSH certificates.
- Backup Manager with opt-in local SQLite snapshots, configurable intervals/retention, integrity verification, safety-backed restore and protected manual/safety copies.
- Windows startup and start-minimized settings, high-contrast theme detection, keyboard navigation, responsive sidebar and DPI-aware sizing.

## Build on Windows

Install Go 1.23 or newer. No Rust, Cargo, Visual Studio, C++ Build Tools, Node.js or Python is required for this pure-Go build.

```powershell
cd path\to\InstaBox_Control_Center
powershell -ExecutionPolicy Bypass -File .\scripts\build-release.ps1
```

The build creates:

- `dist\InstaBoxControlCenter_v2.1.1.exe`
- `dist\InstaBoxControlCenter.exe` (same build, stable filename)
- `dist\InstaBoxControlCenter_v2.1.1.exe.sha256`
- `dist\instabox-control-center.ico` and `.png`

## Run tests

```powershell
go test ./...
go vet -unsafeptr=false ./...
```

## First launch safety

1. Add each InstaBox workspace with its own API key.
2. Confirm that inventory contains only provider-returned machines.
3. Live lifecycle controls are enabled automatically on each launch; the header shows **LIVE WRITES ENABLED**.
4. Manual pause/resume still requires a confirmation dialog and a freshly verified provider state.
5. Interrupted operations are reconciled read-only and are never replayed automatically.
6. Provider cooldown timestamps remain authoritative. One-shot SSH auto-connect never calls the resume API.
7. Metrics are read-only; polling runs only while the VPS Metrics page is active in the foreground and the selected VPS is RUNNING. It does not wake paused/stopped machines.
8. Test one SSH alias and one encrypted backup/restore before relying on the application for operations or OS migration.
9. Remote desktop is available only for verified RUNNING VPSs. It uses InstaBox's managed desktop stream, never exposes a public VNC port, and does not wake/resume a VPS.
10. Managed SSH aliases are automatically kept current by renewing their provider certificate before expiry; the alias name and key pair remain unchanged.

## Documentation

- `docs/USER_GUIDE_v2.1.1.md`
- `docs/PRODUCT_REQUIREMENTS_v2.1.1.md`
- `docs/IMPLEMENTATION_STATUS_v2.1.1.md`
- `docs/RELEASE_ACCEPTANCE_v2.1.1.md`
- `docs/UI_STYLE_AUDIT_v2.1.1.md`
- `docs/USER_GUIDE_v2.1.0.md`
- `docs/PRODUCT_REQUIREMENTS_v2.1.0.md`
- `docs/IMPLEMENTATION_STATUS_v2.1.0.md`
- `docs/RELEASE_ACCEPTANCE_v2.1.0.md`
- `docs/USER_GUIDE_V2.0.0.md`
- `docs/PRODUCT_REQUIREMENTS_v2.0.0.md`
- `docs/V2.0.0_IMPLEMENTATION_STATUS.md`
- `docs/RELEASE_ACCEPTANCE_v2.0.0.md`
- `docs/UI_STYLE_AUDIT_v2.0.0.md`
- `docs/USER_GUIDE_V1.9.0.md`
- `docs/PRODUCT_REQUIREMENTS_v1.9.0.md`
- `docs/RELEASE_ACCEPTANCE_v1.9.0.md`
- `docs/V1.9.0_IMPLEMENTATION_STATUS.md`
- `docs/UI_STYLE_AUDIT_v1.9.0.md`
- `docs/USER_GUIDE_V1.8.0.md`
- `docs/PRODUCT_REQUIREMENTS_v1.8.0.md`
- `docs/V1.8.0_IMPLEMENTATION_STATUS.md`
- `docs/UI_STYLE_AUDIT_v1.8.0.md`
- `docs/RELEASE_ACCEPTANCE_v1.8.0.md`
- `docs/USER_GUIDE_V1.7.0.md`
- `docs/PRODUCT_REQUIREMENTS_v1.7.0.md`
- `docs/V1.7.0_IMPLEMENTATION_STATUS.md`
- `docs/UI_STYLE_AUDIT_v1.7.0.md`
- `docs/RELEASE_ACCEPTANCE_v1.7.0.md`
- `docs/USER_GUIDE_V1.6.0.md`
- `docs/USER_GUIDE_V1.5.0.md`
- `docs/PRODUCT_REQUIREMENTS_v1.6.0.md`
- `docs/V1.6.0_IMPLEMENTATION_STATUS.md`
- `docs/UI_STYLE_AUDIT_v1.6.0.md`
- `docs/RELEASE_ACCEPTANCE_v1.6.0.md`
