# Product Requirements — v1.7.0 Reliability & Security Center

This addendum extends v1.6.0 and preserves all earlier requirements and operational safeguards.

## 1. Local preflight report
- Provide a user-initiated **Run local checks** action on Diagnostics & updates.
- Check app data-directory write/sync/remove ability using a temporary file with restrictive permissions.
- Report the current-session persistence error state without claiming a full SQLite integrity check.
- Check duplicate workspace/VPS IDs and provider VPS references to known workspaces.
- Check enabled non-demo automations for duplicate IDs, valid provider-backed targets, supported Pause/Resume actions, supported ONCE/DAILY/WEEKLY recurrence and a next-run timestamp.
- Flag pending lifecycle operations older than 30 minutes for manual review. Never replay or mutate them.
- Check OpenSSH executable and configured SSH config file presence without reading private-key contents.
- Clearly distinguish local checks from live provider acceptance.

## 2. Privacy-safe diagnostics v2
- Bump diagnostics bundle format to `instabox-control-center-diagnostics-v2`.
- Replace workspace names with generic labels plus stable one-way fingerprints. Replace machine names in event history with fingerprint-based labels where known.
- Fingerprint local and provider operation identifiers.
- Expand redaction to email addresses, bearer/JWT-like tokens, GitHub/Slack tokens, AWS access-key IDs, common secret-token prefixes, quoted secret values, credential-bearing URLs, query strings and PEM blocks.
- Keep export user-initiated and local. No diagnostics upload or network transmission.
- Continue excluding API credentials, private-key material, certificate contents, credential file paths and raw provider JSON.
- Tell users to review the bundle before sharing; redaction is not guaranteed to recognize every custom secret format.

## 3. Safety and non-goals
- Preflight performs no provider API requests and no lifecycle writes.
- Preflight does not wake paused/stopped VPS instances, modify schedules, renew SSH certificates or retry operations.
- No new polling, telemetry persistence or state schema migration.
- Existing v1.6.0 metrics and forecast behavior remains unchanged.

## 4. Compatibility and release gates
- Preserve accounts, VPS inventory, schedules/history, SSH settings, 24-hour certificate requests, resource alert thresholds, backups, themes, startup settings and signed-update verification.
- Tests cover preflight writable-directory behavior, duplicate/dangling references, automation validation, aged pending operations, missing OpenSSH/config, persistence errors and diagnostics redaction/fingerprinting.
- `go test ./...` and `go vet -unsafeptr=false ./...` must pass.
- Windows x64 GUI build, PE AMD64 verification and SHA-256 sidecar verification are required.
- Windows visual/DPI/keyboard QA, live provider acceptance, encrypted backup restore and 72-hour stability remain external acceptance gates.
