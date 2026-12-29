# Product Requirements Roadmap — through v1.9.0

The current v1.7.0 addendum is in `PRODUCT_REQUIREMENTS_v1.7.0.md`; it extends v1.6.0 and preserves all earlier requirements and operational safeguards.

## Milestone roll-up included in v1.0.0

| Milestone | Focus | Final status |
|---|---|---|
| v0.9.2 | Operation recovery, rate limits, backup integrity | Implemented and automated tests pass |
| v0.9.3 | Fleet health, SSH diagnostics, groups/tags/saved views | Implemented and automated tests pass |
| v0.9.4 | Automation pause, dry-run previews, notification rules | Implemented and automated tests pass |
| v0.9.5 | Signed update verification, diagnostics export, security hardening | Implemented; hosting/signing requires product-owner setup |
| v0.9.6 | Responsive UI, high contrast, keyboard navigation, performance hardening | Implemented; visual/resource acceptance requires Windows testing |
| v1.0.0 | Integration, regression coverage and release packaging | Feature-complete release candidate |

## Non-negotiable invariants

1. Only provider-returned VPS instances appear in live inventory.
2. Every workspace uses its own API credentials and account-scoped requests.
3. Live lifecycle authorization is enabled on each interactive GUI launch and after successful restore; startup itself submits no lifecycle write.
4. Uncertain operations are reconciled read-only; non-idempotent POST requests are never blindly replayed.
5. Cooldown/runtime values come from provider responses; missing values are shown as unknown, never guessed.
6. Automation does not bypass provider idle, runtime, quota or cooldown limits.
7. Credentials and private keys are excluded from diagnostics exports and protected in encrypted migration backups.
8. Migration restore is validated and rolls back on failure.
9. A signed update manifest and artifact hash must validate before an update is trusted.
10. Production certification requires live provider acceptance and the 72-hour soak checklist.

## External gates

See `RELEASE_ACCEPTANCE.md`. Live account/API/SSH behavior, Windows GUI behavior, resource budgets, and 72-hour soak cannot be proven by unit tests or cross-compilation.


## v1.0.1 maintenance amendments

- Live lifecycle controls are enabled automatically on every GUI launch and after restore; manual actions remain confirmation-gated.
- Startup recovery never replays interrupted lifecycle operations.
- UI consistency fixes include sidebar focus draw order, neutral initial focus, shared button/panel/status styles, and explicit Workspace Usage states.


## v1.0.2 maintenance amendments

- Standardize explicit icon slots and vertical/horizontal centering against paired text.
- Keep icon font sizing within the available slot height across DPI and compact layouts.
- Preserve all existing VPS workflows and live-write startup behavior.


## v1.1.0 dashboard and inventory workflow milestone

- Actionable Overview dashboard with fleet KPIs, readiness indicators, prioritized attention rows, workspace sync status, recent operations and quick actions.
- Inventory quick filters for favorites, cooldown, stale, pending operations and SSH readiness, composed with search and lifecycle-state filters.
- Dashboard scroll/focus behavior and responsive quick-filter layout.
- Exit criteria: automated tests, static analysis, Windows x64 build and package verification pass; Windows visual and live provider acceptance remain separately recorded.


## v1.2.0 SSH connection-center milestone

- Dedicated SSH connection center with provider-backed machine inventory, alias and local credential-file readiness, certificate-expiry classification, filtering and pagination.
- One-shot non-interactive SSH handshake test using OpenSSH BatchMode, one connection attempt, bounded connect time, no PTY and no remote command; user host-key policy remains authoritative.
- Dashboard SSH readiness navigation, visible Overview scroll hint and non-truncated Recent operations action.
- Exit criteria: unit tests, static analysis, Windows x64 build and package verification pass; live Windows SSH, provider certificate, host-key, DPI and keyboard acceptance remain external gates.


## v1.3.0 metrics monitor and SSH certificate lifetime milestone

- Added a provider-backed CPU, Memory, Network and Disk I/O spline monitor with 1h/24h ranges.
- Automatic metrics reads are limited to the foreground VPS Metrics page for a RUNNING VPS and refresh no more often than every 30 seconds; hidden/minimized/off-page states cancel reads and do not poll.
- Metrics reads are read-only, only run for RUNNING machines and do not wake paused/stopped machines. Only provider-returned per-sample fields are charted; aggregate billing totals and disk capacity are not misrepresented as time-series.
- SSH certificate issuance/refresh requests ask for 86,400 seconds (24 hours); provider-returned expiry remains authoritative.
- Certificate warning classification uses a two-hour window to avoid immediate expiry warnings on a new 24-hour certificate.
- Exit criteria: parser/API tests, Go test/vet, Windows x64 build and package verification pass; Windows visual and live-provider metrics/certificate acceptance remain external gates.

## v1.4.0 Advanced Automation Center milestone

- Replaced Scheduled tasks with Automation Center and added Automation History.
- Added four reusable schedule presets, custom schedule creation, global and per-schedule pause/resume, and cancellation.
- Added engine-level conflict detection for overlapping same-machine schedules.
- Correlated scheduled tasks to provider lifecycle operations and audit events with stable task IDs.
- Added persisted execution outcomes, missed-run counters, CSV history export and startup recovery audit.
- Interrupted one-time dispatches are never replayed; provider operations continue through read-only reconciliation.
- Missed occurrences are skipped after the 30-second dispatch grace period; no catch-up bursts.
- Exit criteria: automated tests, static analysis, selected race tests, Windows x64 build, PE and SHA-256 verification pass; Windows visual, live provider and 72-hour soak remain external gates.


## v1.5.0 Fleet Intelligence milestone

- Explainable 0–100 operational readiness scoring and smart operational findings.
- Persisted CPU/memory alert thresholds; two consecutive provider samples required. Resource evaluation remains strictly foreground-only in the existing VPS Metrics page for a RUNNING VPS.
- Workspace-level operational reporting and current-vs-previous 7-day/30-day tracked-runtime comparisons.
- Privacy-safe intelligence CSV export.
- Runtime is not converted to cost; provider billing values are used only when explicitly returned.
- Exit criteria: automated tests, static analysis, Windows x64 build, PE and SHA-256 verification pass; Windows visual, live provider alert, restore and 72-hour acceptance remain external gates.


## v1.6.0 Advanced Monitoring & Predictive Operations

- Added local CPU/memory descriptive statistics and timestamp-gated trend classification to the existing VPS Metrics page.
- Added bounded, informational straight-line threshold estimates for rising CPU/memory trends; no forecast triggers lifecycle actions.
- Added privacy-safe CSV export of the currently loaded provider sample window.
- Trend calculations reuse in-memory provider samples only; no background polling, new API requests, raw telemetry persistence or state migration.
- Exit criteria: metric insight tests, full Go tests/vet, selected race tests, Windows x64 build and package verification pass; Windows visual, live provider, backup restore and 72-hour acceptance remain external gates.


## v1.7.0 Reliability & Security Center

- Added user-initiated local preflight checks for writable app data directory, current-session persistence status, workspace/VPS references, automation consistency, aged pending operations, OpenSSH availability and SSH config presence.
- Preflight is read-only, local-only and does not call the provider, read credentials or submit lifecycle operations.
- Upgraded diagnostics export to v2 with anonymized workspace/machine labels, fingerprinted operation identifiers and expanded redaction for emails, JWT-like tokens, GitHub/Slack tokens, AWS access-key IDs, common secret-token prefixes, quoted secrets, credential URLs and PEM material.
- Exit criteria: Go tests/vet, selected race tests, Windows x64 build, PE AMD64 and SHA-256 verification pass; Windows visual/DPI/keyboard QA, live provider acceptance, backup restore and 72-hour stability remain external gates.


## v1.8.0 Operation Recovery & Provider Diagnostics

- Added operation queue filters and dedicated search without changing persisted state.
- Added deterministic, local guidance for lifecycle operation states and common provider/API failure classes.
- Long-running operations are highlighted for read-only inspection; no automatic retry or replay is permitted.
- Reconciliation controls are only shown when the engine accepts read-only reconciliation for that state.
- No new provider polling, telemetry persistence or schema migration.
- Exit criteria: automated tests, static analysis, race tests where available, Windows x64 build, PE AMD64 and SHA-256 verification; Windows visual/live provider/restore/72-hour acceptance remain external gates.


## v1.9.0 Backup & Restore Center
- Added opt-in local database snapshot scheduling with configurable interval and retention; default is off.
- Snapshots use SQLite online backup, are integrity-checked before promotion, and are cataloged locally.
- Retention only prunes automatic snapshots; manual and safety snapshots are protected.
- Added read-only verification and explicit, safety-backed restore.
- Database-only snapshots exclude credentials and SSH private keys; full encrypted migration backup remains manual.
- No provider requests or lifecycle actions are triggered.


## v2.0.0 Secure Application Update Manager milestone

- Direct staging of newer artifacts from an Ed25519-verified HTTPS release manifest.
- Bounded streaming downloads, HTTPS-only redirects, optional signed artifact-size validation, SHA-256 verification and Windows x64 PE validation.
- Same-directory atomic promotion, verified staged-file reuse, progress reporting and a manual installer handoff.
- No automatic executable replacement, background updater service or scheduled task.
- Exit criteria: Go tests, static analysis, targeted race tests, Windows x64 build, PE AMD64 and SHA-256 checks; real signed-feed and Windows installation acceptance remain external.
