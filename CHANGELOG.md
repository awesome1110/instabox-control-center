# Changelog

## v1.0.2 — icon and typography alignment

### Visual refinements
- Replaced implicit icon drawing bounds with explicit icon slots aligned to the exact text bounds.
- Centered Segoe MDL2 icons horizontally and vertically in navigation, page headers, workspace cards, cooldown notices, SSH setup panels and machine rows.
- Normalized icon sizing within short controls so glyphs do not clip at compact window heights or high DPI.
- Kept text and icon layout responsive to the existing DPI and user-scale settings.
- Preserved dark, light and Windows high-contrast palettes, keyboard focus, live-write authorization and all VPS workflows.

### Validation boundary
- Go unit tests, race tests, static analysis and Windows x64 cross-compilation are required for this patch.
- The native Windows UI must still be visually checked on the target Windows machine at multiple display scales and window sizes.

## v1.0.1 — UI consistency and live-write startup behavior

### Visual fixes
- Fixed the sidebar focus-ring draw order so keyboard focus decoration no longer paints over navigation labels.
- Start with neutral keyboard focus; Tab and Shift+Tab move focus predictably.
- Renamed the sidebar section label to NAVIGATION and improved nav text width/vertical centering.
- Standardized card corner radius, button alignment, primary-button contrast and status-pill styling.
- Reworked Workspace Usage with account health pills, explicit not-loaded/loading/error/empty states, refresh actions and two-column provider-metric cards.
- Added a visible scroll hint when additional usage fields/workspaces are below the fold.

### Live-write behavior
- Live lifecycle controls are enabled on every GUI startup and immediately after successful database or encrypted migration restore.
- Removed the top-bar enable/disable toggle; the top bar now displays a persistent LIVE WRITES ENABLED status.
- Manual lifecycle actions remain confirmation-gated and require fresh provider state.
- Startup recovery remains read-only: interrupted or uncertain operations are reconciled, never blindly replayed.
- Existing saved schedules remain user-authorized instructions and execute only at their due time after provider/account/state/cooldown checks.

### Validation boundary
- Automated Go tests, race tests, static analysis and Windows x64 cross-compilation are required for this patch.
- Live Windows rendering, real InstaBox pause/resume, SSH and restore acceptance still require testing on the target Windows machine.

## v1.0.0 — Feature-complete release candidate (superseded by v1.0.1)

This release consolidates the remaining v0.9.x roadmap milestones on top of the v0.9.2 reliability baseline.

### Fleet and organization (v0.9.3 milestone)
- Added fleet health summaries for workspaces, machine states, stale inventory, cooldowns, pending operations, SSH readiness and expiring certificates.
- Added local VPS groups, tags, favorites and saved views with account/group/state/tag/favorite/cooldown/stale/pending/SSH-ready filters.
- Added non-destructive SSH diagnostics for OpenSSH discovery, alias resolution, identity/certificate files, gateway DNS and TCP reachability.

### Automation and notifications (v0.9.4 milestone)
- Added global automation pause, persisted independently from session-scoped live-write authorization.
- Added dry-run previews for one-time and recurring schedules, including workspace, machine state, cooldown, pending operation, account health, rate limit and next-run checks.
- Added configurable cooldown, operation, workspace and certificate notification rules with quiet hours and IANA time-zone support.
- Added cooldown pre-expiry warnings and persisted notification deduplication.
- Scheduled actions are skipped/audited when live writes are not explicitly enabled in the current session; no automatic resume is used to bypass provider runtime limits.

### Signed update and diagnostics (v0.9.5 milestone)
- Added Ed25519 signed manifest verification with a pinned public key.
- Added HTTPS-only manifest retrieval, bounded payload size, redirect restrictions, version comparison and SHA-256 artifact verification.
- Added a release-manifest signing utility; private signing key is kept outside the source archive and executable.
- Added redacted support diagnostics with hashed workspace/machine references and secret/PEM redaction.

### Accessibility, responsive layout and hardening (v0.9.6 milestone)
- Added Windows high-contrast preference detection and high-contrast palette.
- Added Tab/Shift+Tab keyboard navigation, Enter activation, Escape focus clearing, Ctrl+F search and F5 workspace sync.
- Added collapsed navigation for narrower displays and compact settings layouts.
- Preserved DPI-aware sizing and existing dark/light themes.
- Added validation for imported groups, saved views, tags, notification timing and update URLs.

### v1.0.0 integration
- Preserved multi-account API isolation, operation recovery, provider rate-limit backoff, encrypted migration backup/restore, startup settings, runtime/cooldown manager and SSH alias integration.
- Enforced read-only startup: live lifecycle writes are session-scoped and reset after restart or restore.
- Added regression coverage for organization, saved views, schedule authorization, global automation pause, notification quiet hours, cooldown warnings, signed manifests, diagnostics redaction and artifact verification.

### Not included / still requiring external acceptance
- Authenticode code signing.
- Optional Windows service and authenticated Named Pipe IPC.
- A hosted update-manifest endpoint (the client supports a configurable HTTPS URL).
- Live InstaBox workspace tests, Windows GUI acceptance and 72-hour soak testing.
