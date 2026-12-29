# v1.0.2 Release Acceptance Checklist

Run these checks on the target Windows 11 machine before treating this release candidate as production-certified.

## Installation and startup
- [ ] Launch `InstaBoxControlCenter_v1.0.2.exe` from a normal user profile.
- [ ] Confirm no Go/Rust/Visual Studio/Node/Python runtime is needed.
- [ ] Enable Run at Windows startup; sign out/in and verify it launches once.
- [ ] Enable Start minimized; verify tray behavior and restore/exit behavior.
- [ ] Disable startup; confirm the registry startup entry is removed.

## Display and accessibility
- [ ] Confirm sidebar navigation labels are visible with initial neutral keyboard focus; Tab/Shift+Tab focus rings must not obscure text.
- [ ] Confirm every navigation icon is centered against its label at 100%, 125%, 150% and 200% scaling.
- [ ] Inspect page-title icons, workspace cards, cooldown notices, SSH panels and machine rows for consistent icon/text vertical alignment.
- [ ] Resize between expanded and collapsed navigation and verify icon slots remain centered without clipping.
- [ ] Inspect Workspace Usage with no accounts, one account not loaded, loading, API error, empty provider response and populated metrics.
- [ ] Test 100%, 125%, 150% and 200% Windows display scaling.
- [ ] Move between monitors with different DPI settings.
- [ ] Test narrow window widths and collapsed navigation.
- [ ] Enable Windows High Contrast and confirm palette changes.
- [ ] Navigate with Tab/Shift+Tab, Enter and Escape; test Ctrl+F and F5.
- [ ] Confirm all pages remain scrollable and controls remain reachable.

## Multi-account and provider operations
- [ ] Connect at least two separate InstaBox workspaces with their own API keys.
- [ ] Confirm inventory is fetched from each workspace and no fictional VPS appears.
- [ ] Confirm identical provider machine IDs in different workspaces remain isolated.
- [ ] Verify the top bar reports LIVE WRITES ENABLED immediately after startup.
- [ ] Confirm startup does not replay interrupted/uncertain operations; recovery performs read-only reconciliation only.
- [ ] Pause/resume one test VPS and confirm the manual confirmation dialog, provider operation tracking and final state verification.
- [ ] Disconnect during an operation; restart the app and confirm read-only reconciliation without blind replay.
- [ ] Trigger a provider 429 response in a test workspace; confirm only that workspace backs off.
- [ ] Confirm global automation pause stops due scheduled actions.
- [ ] Confirm saved schedules execute only at their configured due time after account, machine, state, pending-operation and cooldown checks; missed runs are skipped/audited.
- [ ] Confirm a schedule preview blocks stale, pending, cooldown, rate-limited or invalid machine states.

## SSH
- [ ] Generate an alias using the account-specific SSH certificate workflow.
- [ ] Confirm the Windows OpenSSH config preserves unrelated entries.
- [ ] Run local SSH diagnostics for a configured alias.
- [ ] Confirm `ssh <alias>` reaches the expected machine after a verified resume and certificate refresh.
- [ ] Confirm an expired/missing certificate is diagnosed and refreshed without switching the global InstaBox CLI account.

## Cooldown and notifications
- [ ] Verify cooldown start/end against provider-returned values.
- [ ] Verify pre-expiry warning timing and quiet-hours suppression.
- [ ] Confirm no guessed cooldown duration is shown when provider data is unavailable.
- [ ] Confirm no pause/resume loop is used to circumvent provider runtime or cooldown policy.

## Backup and restore
- [ ] Export a full encrypted migration backup with a strong passphrase.
- [ ] Confirm API keys/private SSH keys are not present in plaintext in the backup.
- [ ] Restore into a clean Windows profile or test machine.
- [ ] Confirm workspaces, machines, tags, groups, saved views, schedules and settings restore.
- [ ] Confirm live writes are enabled after restore, provider machine states remain uncertain until fresh sync, interrupted operations are not replayed, and SSH certificates are regenerated.
- [ ] Confirm wrong passphrase and corrupted backup are rejected without replacing the current database.

## Diagnostics and updates
- [ ] Export a diagnostics bundle and inspect it for secrets before sharing.
- [ ] Host a test manifest over HTTPS signed by the matching Ed25519 private key.
- [ ] Confirm invalid signatures, HTTP URLs, wrong product/architecture and tampered artifacts are rejected.
- [ ] Confirm downloaded artifact SHA-256 verification succeeds for the correct EXE and fails for a modified file.

## Performance and soak
- [ ] Measure idle RAM and CPU after 15 minutes.
- [ ] Measure normal load with 100 VPS / 10 workspaces if available.
- [ ] Record UI responsiveness during synchronization and background polling.
- [ ] Run continuously for 72 hours; inspect memory growth, CPU, API error rates, notification duplication and recovery behavior.
- [ ] Attach the measurements and logs to the release record.

A release is not production-certified until all applicable checks are completed and recorded. Automated tests and Windows cross-compilation do not replace live acceptance.


Current release-specific acceptance is tracked in `RELEASE_ACCEPTANCE_v1.2.0.md`.
