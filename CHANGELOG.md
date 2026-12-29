# Changelog

## v2.1.5 — Always-On Dry Run

- Added **Switch to dry run / Switch to live** for always-on machines. Dry run applies every check but never sends Resume; it logs "WOULD SEND RESUME NOW (NOTHING SENT)" once per pause, does not count toward the attempt cap and needs no live writes.
- Dry run is cleared when always-on is disabled or a backup is restored.
- Live-mode safeguards are unchanged. Live InstaBox acceptance is still required.


## v2.1.4 — Always-On Machines

- Added **Mark always-on** on the Runtime & cooldown page. When InstaBox pauses a marked VPS at its maximum runtime, the app waits for the provider-reported cooldown to end and then sends one Resume request.
- Safeguards: no resume during a cooldown, a 2-minute settle delay after the pause, at least 5 minutes between attempts, and automatic disable after 3 attempts that do not reach RUNNING. No pause/resume cycling, pings or artificial activity.
- The flag is cleared on backup restore and must be re-enabled.
- Added a regression test and a guide section. Live InstaBox acceptance is still required, and the user must confirm the InstaBox terms permit automatic resume after cooldown.


## v2.1.3 — Correct Active VNC Output Resolution

### Root-cause correction
- Fixed a false-positive in v2.1.2: `xrandr --fb WIDTHxHEIGHT` can enlarge the X screen framebuffer while leaving the connected Xvnc output at its previous mode. This produced the small desktop image and black unused area visible in the viewer.
- The resize workflow now queries the connected RandR output (normally `VNC-0` on InstaBox display `:1`), confirms that the requested mode is available, and selects it with `xrandr --output OUTPUT --mode WIDTHxHEIGHT --pos 0x0`.
- Verification now reads the active mode from the connected output line, not `Screen 0: current`, so a larger framebuffer cannot be mistaken for a correctly resized VNC desktop.
- The local viewer header now shows the provider-reported or verified active display dimensions and a resolution warning when resizing fails. This remains visible after remote-link renewal.
- Preserves the existing desktop session and VPS lifecycle state; no VPS restart is performed.

### Validation
- Added regression tests for the exact failure mode: a 1920×1080 root framebuffer with a still-640×480 connected VNC output must be reported as 640×480, not success.
- Added active-output mode selection, unavailable-mode, viewer status and renewal-persistence tests.
- Full Go tests, Go vet, targeted race tests, Windows x64 build and cross-platform checks passed in the build environment.
- Live InstaBox acceptance is still required to verify the 1920×1080 output mode and resulting viewer canvas on the user's VPS.

## v2.1.2 — Live Desktop Resolution Correction

### Actual Linux framebuffer resize
- Identified why custom dimensions did not take effect: InstaBox's `desktop.start` operation leaves an already-running desktop unchanged.
- Added a bounded adapter for the documented machine exec endpoint.
- Applies the requested geometry to the live X display `:1` with `xrandr --fb WIDTHxHEIGHT`; this changes the running Xvnc framebuffer without restarting the VPS or killing the desktop session.
- Reads `xrandr --current` and verifies the actual framebuffer before opening the remote viewer.
- Keeps the viewer usable when resize fails, but clearly reports the actual geometry and the reason the requested size was not applied.
- Shows resolution verification in the active Remote desktop page and records requested/actual geometry in Activity history.
- Uses validated integer dimensions only, a 20-second command timeout and the owning workspace credential. No API key or command is sent to browser content.
- Does not expose a public VNC port or issue VPS lifecycle operations for display resizing.

### Validation
- Full Go unit tests passed.
- Go vet passed.
- Targeted core/desktopviewer race tests passed.
- Windows x64 GUI build, Windows test-binary cross-compilation and Windows vet passed.
- Live InstaBox Xvnc resize and Windows visual acceptance remain external checks.

## v2.1.1 — Remote Desktop Connection & Display Mode Fixes

### Stream response compatibility and diagnostics
- Reworked desktop stream response parsing to accept the documented `{url, expiresAt}` response plus common `data`/`stream`/`result` envelopes and URL/expiry field-name variants.
- Accepts RFC3339 expiry strings and Unix seconds/milliseconds; accepts provider-reported relative expiry fields when supplied.
- Allows valid HTTPS URLs with fragments (the fragment is part of the browser URL and is not sent in the HTTP request) while continuing to reject HTTP, malformed URLs, user-info credentials, missing expiry and already-expired links.
- Replaced the generic validation failure with specific, secret-safe error messages; provider bearer URLs are never included in errors.

### Windowed and full-screen remote desktop
- Opens Edge/Chrome app mode as a normal resizable window by default instead of forcing OS-level full screen at launch.
- Added an in-viewer display-mode toggle that switches between windowed and browser full-screen without reloading the iframe or changing the provider session.
- Added dynamic button labels, `fullscreenchange` synchronization, Escape/F11/Alt+Enter keyboard handling and a windowed fallback message.
- Preserved the remote desktop session, link renewal and iframe state when changing display mode; only the explicit close action revokes provider links.
- Renamed the main action to “Open desktop viewer” and clarified the window/full-screen behavior.

### Validation
- Added API tests for wrapped snake_case responses, fragment-bearing URLs, Unix-millisecond expiries and explicit HTTPS rejection.
- Added viewer tests for fragment-bearing provider URLs and both display-mode transitions.
- Full Go tests, Go vet, targeted race tests and Windows x64 cross-build passed in this build environment. Live provider acceptance and Windows browser visual testing remain external gates.

## v2.1.0 — Remote Desktop & Automatic Credential Renewal

### InstaBox remote desktop
- Added a Remote desktop page for real, verified RUNNING VPSs using InstaBox's documented desktop-start and desktop-stream endpoints.
- Added configurable per-machine desktop dimensions with 1280×800, 1600×900, 1920×1080 and 2560×1440 presets plus custom width/height; bounds follow provider documentation (800–2560 × 600–1600).
- Persisted desktop dimensions in machine state so they survive app restart and encrypted migration.
- Added a loopback-only, random-path viewer wrapper that embeds the provider desktop page, opens in Edge/Chrome app mode and supports full-screen and reconnect controls.
- Added 24-hour interactive stream links and automatic renewal five minutes before expiry; the wrapper updates its iframe when a replacement link is ready and respects provider Retry-After delays.
- Kept provider bearer URLs in memory only; no API key is sent to the browser or stream URL persisted.
- Closing the viewer or exiting normally revokes provider stream links without stopping or pausing the VPS.
- Documented the provider behavior that an already-running desktop is left unchanged by repeated start calls; dimensions apply on fresh desktop initialization. No undocumented resize/stop endpoint or VPS restart is used.

### Automatic SSH certificate renewal
- Added automatic renewal when a managed SSH certificate has two hours or less remaining, or its stored expiry is missing.
- Renewal is restricted to fresh, verified RUNNING VPSs with an enabled, connected, non-rate-limited workspace and no active cooldown.
- Preserves the existing local SSH alias and account-specific key pair while refreshing the certificate, gateway host/port/user and host CA trust in the managed OpenSSH configuration.
- Added retry backoff and provider cooldown/Retry-After handling; paused/stopped/uncertain VPSs are not issued certificates until they are verified running.
- No scheduled task or background service is installed; renewal runs only while Control Center is running.

### Validation boundary
- Added API contract tests for desktop start dimensions, interactive stream TTL, revocation, invalid bounds and no-lifecycle behavior on paused VPSs.
- Added loopback viewer tests for full-screen wrapper, no-store session endpoint, automatic URL rotation, URL validation and link revocation.
- Added an engine test proving automatic SSH certificate renewal preserves the alias and rewrites the managed OpenSSH config.
- Full Go tests, static analysis, targeted core/desktopviewer race tests and Windows x64 cross-build passed. Windows visual/browser QA, live provider desktop and SSH renewal tests, encrypted migration restore and 72-hour stability remain external acceptance gates.

## v2.0.0 — Secure Application Update Manager

### Signed update download and staging
- Added direct HTTPS artifact download from the already verified Ed25519-signed release manifest.
- Added streaming downloads with a 128 MiB hard limit, HTTPS-only redirects and optional signed artifact-size validation.
- Added SHA-256 and Windows PE32+/AMD64 checks before an artifact can be promoted into the updates staging directory.
- Downloads are written to same-directory temporary files and atomically promoted only after verification.
- Existing staged files are reused only after their hash and executable architecture are re-verified.
- Added progress reporting, staged-release status and an Open staging folder action.

### Installation safety and release tooling
- Kept installation manual: the running executable is never replaced and no background updater service or scheduled task is installed.
- Added an encrypted migration backup reminder before manual installation.
- Updated release scripts to derive versioned executable names from VERSION and verify the core application version matches.
- Added v2.0.0 product requirements, user guide, implementation status, UI audit and release acceptance documentation.

### Preserved safeguards
- Existing multi-workspace isolation, live-write startup authorization, confirmation-gated manual lifecycle actions, provider-authoritative cooldowns, non-replayed lifecycle operations, automation, 24-hour SSH certificate requests, foreground-only metrics monitoring, Fleet Intelligence, diagnostics redaction and encrypted backups remain unchanged.
- Update downloads do not call provider APIs, trigger VPS lifecycle actions, refresh SSH certificates or start metrics polling.

### Validation boundary
- Added tests for signed artifact size validation, HTTPS download, SHA-256 mismatch rejection, PE32+/AMD64 validation, progress and safe staged-file reuse.
- Full Go tests, static analysis, targeted race tests, Windows x64 build and PE verification passed. The portable package race run did not complete within the available execution window and is not claimed as passed.
- Windows UI/DPI/keyboard QA, real signed-feed download, installation over v1.9.0, encrypted migration restore and 72-hour stability remain external acceptance gates.

## v1.9.0 — Backup & Restore Center

### Local database backup management
- Added an opt-in automatic SQLite snapshot policy (off by default) with 6/12/24/48-hour intervals and 3/7/14/30-copy retention.
- Automatic snapshots run while Control Center is running, including minimized or in the system tray; they do not install a Windows scheduled task or run while the app is fully exited.
- Missed scheduled times produce at most one snapshot after restart; failures retry no sooner than one hour later.
- Snapshots are written to temporary files and promoted only after integrity and application-state verification; incomplete temp files from an interrupted prior process are cleaned at startup.

### Integrity and recovery
- Added SQLite `quick_check` and `app_state` payload validation through the Windows system SQLite integration.
- Added a local backup catalog, Verify newest and Restore newest workflows.
- Restore creates and verifies a pre-restore safety snapshot before applying the selected database snapshot. Existing engine restore guards remain authoritative.
- Automatic retention deletes only app-managed automatic snapshots; manual and safety backups are preserved.
- Explicitly distinguishes database-only backups from encrypted full migration backups containing credentials and SSH private keys.

### Preserved safeguards
- No provider API calls, lifecycle requests, SSH certificate refreshes or metrics polling are triggered by backup operations.
- No backup passphrase is stored. Full encrypted migration backup remains manual and now preserves the automatic database-backup enabled/interval/retention policy.
- Existing signed update verification, multi-workspace isolation, live-write startup authorization, manual confirmation, 24-hour SSH certificate requests, automation and foreground-only metrics polling remain intact.


### Operation queue improvements
- Added status filters for all, needs review, active, failed and completed lifecycle operations, with live counts.
- Added a dedicated operation search that matches VPS name, action, state, saved provider error and recovery guidance.
- Added concise, read-only explanations for successful, pending, cooldown, rate-limit, authentication, permission, conflict, missing-resource, validation, network and provider-service outcomes.
- Long-running active operations are highlighted after five minutes so users can inspect the existing provider operation rather than create a duplicate.
- Added explicit next-step guidance for unresolved operations. Check status remains available only for states that the engine permits read-only reconciliation on; terminal failures do not show a misleading reconciliation button.
- Added Ctrl+F support for the Operation Queue search.

### Safety and compatibility
- No lifecycle retry, automatic replay, new provider polling, telemetry persistence or state schema migration was added.
- Existing Check status and Close as not applied actions retain their provider-read validation and confirmation safeguards.
- Existing account isolation, live-write startup authorization, confirmation-gated manual actions, provider-authoritative cooldowns, 24-hour SSH certificate requests, foreground-only metrics monitoring, automation schedules, diagnostics v2 and encrypted backup/restore remain unchanged.

### Validation boundary
- Added table-driven tests for operation-state classification, provider error categories, aging thresholds and safe recovery guidance.
- Required release checks: full Go tests, static analysis, full race suite where runtime permits, Windows x64 build, PE AMD64 verification and SHA-256 verification.
- Windows visual/DPI/keyboard QA, live provider acceptance, encrypted backup restore and 72-hour stability remain external acceptance gates.

## v1.7.0 — Reliability & Security Center

### Read-only local preflight
- Added a local preflight report for application data-directory write access, current-session persistence status, workspace/VPS reference consistency, saved automation consistency, aged pending lifecycle operations, OpenSSH availability and SSH config presence.
- Checks are local and read-only. They do not call the InstaBox API, read credential contents, submit lifecycle actions, modify schedules or wake VPS instances.
- Enabled automations with missing targets or unsupported action/recurrence values are reported; stale pending operations are surfaced for manual reconciliation, never automatically replayed.

### Diagnostics privacy hardening
- Upgraded support bundle format to diagnostics v2.
- Workspace labels and machine references are anonymized/fingerprinted; local and provider operation identifiers are fingerprinted.
- Added redaction for email addresses, JWT-like tokens, GitHub/Slack tokens, AWS access-key IDs, common secret-token prefixes, quoted secret values, credential-bearing URLs and PEM material.
- Kept diagnostics export user-initiated and limited to the existing local application state. Review the JSON before sharing it.

### Preserved safeguards
- No new provider polling or background telemetry.
- No lifecycle API writes from preflight.
- Existing live-write authorization, manual confirmations, provider-authoritative cooldowns, non-replayed interrupted operations, automation schedules, 24-hour SSH certificate requests, foreground-only metrics monitoring, encrypted backups and signed-update verification remain unchanged.

### Validation boundary
- Added tests for local preflight checks, stale operation warnings, duplicate/dangling state, SSH readiness, persistence errors and diagnostics redaction/fingerprinting.
- Full Go tests, static analysis, selected race tests, Windows x64 cross-build, PE AMD64 and SHA-256 verification are required.
- Windows visual/DPI/keyboard QA, live provider acceptance, encrypted backup restore and 72-hour stability remain external gates.

## v1.6.0 — Advanced monitoring and predictive operations

### Resource trend insights
- Added current, average and peak CPU/memory statistics to the existing foreground-only VPS Metrics monitor.
- Added timestamp-gated trend classification. At least four valid timestamped samples spanning 90 seconds are required.
- Added bounded straight-line CPU/memory threshold arrival estimates for rising trends only, using at most the latest 20 provider samples and a 24-hour display horizon.
- Forecasts are informational only and never trigger lifecycle actions, modify schedules or submit provider writes.
- Memory utilization requires provider-reported used and total bytes; missing or implausible values remain unavailable.

### Metrics export and safeguards
- Added CSV export of the currently loaded provider sample window with UTC timestamps and provider-returned fields only.
- Missing metrics remain blank; credentials, private keys, certificates, credential paths and raw provider payloads are excluded.
- Trend analysis is local computation over already loaded samples. No new polling, background telemetry, raw-sample persistence, state migration or provider writes were added.
- Existing 30-second foreground-only polling, cancellation, no-wake behavior, two-sample resource alerts, automation safeguards and all v1.5.0 settings are preserved.

### Validation boundary
- Added tests for trend classification, timestamp/sample requirements, forecast horizon, memory validity and CSV privacy.
- Automated tests, static analysis, selected race tests, Windows x64 build, PE AMD64 and SHA-256 verification are required for this release.
- Windows visual/DPI/keyboard QA, live provider acceptance, encrypted backup restore and 72-hour stability remain external release gates.

## v1.5.0 — Fleet Intelligence and operational reporting

### Fleet intelligence
- Added explainable per-VPS operational readiness scores with visible score deductions for stale/uncertain provider state, failed states, degraded workspaces, pending/failed lifecycle operations, incomplete SSH setup, certificate expiry and active cooldown.
- Added smart findings for workspace disablement/rate limits/degraded synchronization, stale or uncertain VPS state, provider-reported failure, long-pending lifecycle operations, recent failed/unresolved operations and SSH certificate expiry.
- Added workspace-level machine counts, state distribution, stale/pending counts, recent failure counts and tracked runtime.
- Added 7-day and 30-day runtime comparisons against the preceding equal-length period using recorded application sessions and existing confidence labels.
- Added redacted operational CSV export. Private-key paths, API credentials and certificates are not included.

### Resource threshold alerts
- Added persisted CPU and memory alert thresholds (defaults: CPU 85%, memory 90%) with 5-point controls and an enable/disable switch.
- Alerts require two consecutive provider samples above threshold and use provider-returned CPU and memory-used/total values only. Missing memory totals remain unknown.
- Evaluation and notification are strictly limited to the visible foreground VPS Metrics page for a RUNNING VPS. Existing 30-second metrics polling and cancellation rules remain unchanged; no background metrics polling was added.
- Resource notifications respect the application's notification setting and configured quiet hours.

### Reporting boundaries and safeguards
- Runtime remains application-tracked and is not converted into estimated dollars. Billing/cost amounts are only displayed when explicitly returned by InstaBox in Workspace Usage.
- Historical comparisons in Fleet Intelligence use recorded runtime sessions. CPU/memory history remains provider-supplied in the foreground-only VPS Metrics monitor; no synthetic history is created.
- Existing provider account isolation, live-write startup behavior, confirmation-gated manual lifecycle actions, provider-authoritative cooldowns, non-replayed interrupted operations, encrypted backups, 24-hour SSH certificates and signed-update verification are preserved.

### Validation boundary
- Added unit tests for score explanations, runtime comparisons, demo exclusion, resource-alert thresholds, missing memory totals and privacy-safe CSV export.
- Automated Go tests, static analysis, Windows x64 cross-build, PE AMD64 and SHA-256 verification are required for this release.
- Windows visual/DPI/keyboard QA, live provider alert behavior, backup migration acceptance and 72-hour stability remain external release gates.

## v1.4.0 — Advanced Automation Center

### Automation Center and reusable presets
- Replaced Scheduled tasks with a dedicated Automation Center and added a separate Automation History page.
- Added reusable Weekday start, Weekday stop, Daily start and Daily stop templates. Each template creates a saved schedule only and still requires a preview and explicit confirmation.
- Added active/paused/completed/needs-review summaries and preserved the persistent global automation pause.
- Added per-schedule Pause, Resume and Cancel controls. Resuming recurring schedules recalculates the next future occurrence; expired one-time schedules are closed as missed.
- Added engine-level duplicate/opposing schedule conflict detection, including daily/weekly overlaps and one-time occurrences within one minute. Paused schedules do not reserve a time slot; resume rechecks conflicts.

### Execution history and recovery
- Correlated scheduled tasks, lifecycle operation records and audit events with a stable task ID.
- Persisted schedule name/template, creation time, run/missed counts, last attempt, last result and last error.
- Added searchable newest-first Automation History and redacted CSV export.
- Added startup recovery audit and interruption handling. Interrupted one-time dispatches are marked NOT REPLAYED; already-persisted provider operations use read-only reconciliation.
- Added dispatch-time revalidation so a global/per-schedule pause applied before submission prevents a due lifecycle request. Missed runs remain skipped after the 30-second grace period; no catch-up bursts or blind retries.

### Validation boundary
- Go tests, static analysis, selected race tests, Windows x64 GUI build, Windows x64 core test-binary cross-compilation, PE AMD64 verification and SHA-256 package verification passed.
- Windows visual/DPI/keyboard testing, live InstaBox lifecycle acceptance, clean-profile backup restore and the 72-hour soak remain external release gates.

## v1.3.0 — metrics monitor and 24-hour SSH certificates

### VPS Metrics monitor
- Added a four-panel CPU, Memory, Network and Disk I/O spline-chart monitor with 1h and 24h ranges.
- Added provider timestamp parsing, CPU percentage plotting and memory used/total byte mapping.
- Added optional per-sample Network and Disk I/O series; absent values remain explicit no-data states. Disk capacity and aggregate egress are not fabricated into I/O time-series.
- Added 30-second refresh only while the VPS Metrics page is active in the foreground and the selected VPS is RUNNING; page/app focus loss, minimize and tray hide cancel in-flight reads and pause future requests.
- Metrics reads remain read-only, only run for a RUNNING VPS, and do not wake paused/stopped instances.

### SSH certificate lifetime
- All SSH certificate issuance and refresh requests now ask the provider for `ttlSeconds: 86400` (24 hours).
- The provider-returned expiry remains authoritative and is stored/displayed as returned.
- Changed the certificate warning window from 24 hours to two hours so newly issued 24-hour certificates are not immediately flagged as expiring.
- Renamed the SSH center valid-certificate filter to `CERTS VALID >2H`.

### Validation boundary
- Added tests for provider metrics parsing, timestamp order, memory byte fields, optional Network/Disk I/O fields, and avoiding disk-capacity-as-I/O errors.
- Added an API test asserting the SSH certificate request asks for exactly 86,400 seconds.
- Windows live metrics field availability, visual/DPI testing, live 24-hour certificate expiry verification, clean-profile restore and the 72-hour soak remain external release gates.

## v1.2.0 — SSH connection center and connection verification

### SSH connection center
- Added a dedicated connection center showing provider-backed VPS inventory, configured aliases, missing setup, credential-file issues and tracked certificate-expiry metadata.
- Added searchable and filterable VPS selection with pagination for larger fleets.
- Added direct actions for local diagnostics, certificate refresh, alias management and one-terminal launch.
- Added an explicit one-shot SSH handshake test using the selected OpenSSH config, BatchMode, a connection timeout, one connection attempt, no PTY and no remote command.
- Handshake testing respects the user's configured host-key policy and reports success only when OpenSSH completes the authentication/session handshake successfully.
- Kept diagnostics non-login and separate from the active handshake test.

### Dashboard and visual refinements
- Routed SSH setup attention and the SSH quick action to the connection center.
- Increased the Recent operations action width and added a compact label for narrower layouts.
- Added an Overview footer scroll hint when content extends below the viewport.
- Reflowed SSH center filters, cards and diagnostic actions for narrower windows.

### Safety and validation boundary
- SSH handshake testing is user-initiated, non-interactive and does not issue InstaBox lifecycle API calls or remote shell commands.
- Certificate refresh remains an explicit user action; no automatic refresh loop or SSH retry loop was introduced.
- Provider account isolation, live-write startup behavior, confirmation-gated pause/resume, provider-authoritative cooldowns, encrypted backup/restore and interrupted-operation safeguards are preserved.
- Windows live SSH acceptance, DPI/keyboard visual QA, real provider/certificate testing, clean-profile restore and the 72-hour soak remain external release gates.

## v1.1.0 — dashboard and VPS workflow upgrade

### Dashboard
- Rebuilt Overview as a command center with clickable fleet KPIs for total, running and paused VPS instances and tracked runtime today.
- Added readiness indicators for stale inventory, provider cooldowns, machines with pending operations and SSH setup gaps.
- Added quick navigation and a Sync all action for enabled, non-demo workspaces.
- Added a prioritized Needs attention list with direct navigation to VPS details.
- Added per-workspace sync freshness and status, plus recent operation summaries.
- Made the Overview page participate in normal scrolling and keyboard focus navigation.

### VPS inventory
- Added one-click inventory filters for Favorites, Cooldown, Stale, Pending and SSH ready.
- Quick filters compose with the existing search query and lifecycle-state filter.
- Quick filters reuse the existing saved-view filtering rules and do not mutate provider inventory.
- Applying or clearing a saved view correctly resets transient quick-filter state.

### Reliability and compatibility
- Preserved account isolation, provider-only inventory, provider-authoritative cooldowns, confirmation-gated lifecycle actions, read-only reconciliation and one-shot SSH reconnect behavior.
- Preserved live lifecycle authorization on GUI startup; authorization does not itself submit provider writes.
- Added v1.1.0 release acceptance, requirements, user guide and UI audit documentation.
- Windows live-provider acceptance, visual QA at multiple DPI levels and the 72-hour soak remain external release gates.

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
