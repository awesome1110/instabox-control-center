# InstaBox Control Center — Product Requirements Specification

**Document version:** 1.0.2  
**Baseline reviewed:** v1.0.1 source package and v1.0.2 visual-alignment amendments  
**Target product:** Windows 11 x64 desktop application  
**Implementation baseline:** Go 1.23+, native Win32/GDI UI, CGO disabled, embedded SQLite  
**Document status:** Expanded requirements proposal; this document does not claim that all requirements are implemented.

---

## 1. Purpose

InstaBox Control Center is a lightweight Windows desktop application for managing multiple InstaBox workspaces and their VPS machines from one place. It must provide trustworthy inventory, lifecycle operations, runtime/cooldown visibility, SSH access, monitoring, automation, and full migration backup without depending on the global InstaBox CLI login.

This specification consolidates the existing v0.9.1 product-improvement roadmap and expands it using the product decisions established during development:

- Multiple InstaBox accounts must work independently on one Windows computer.
- The application must use direct, account-scoped API authentication; it must not depend on the global InstaBox CLI account.
- Production inventory must contain only real provider machines. Synthetic/demo VPS records must never be silently created.
- SSH aliases must allow commands such as `ssh myvps1` and must use InstaBox-issued SSH gateway configuration and short-lived certificates.
- Provider runtime and cooldown values must be authoritative. The application must not invent fixed cooldowns or attempt to evade provider limits.
- The application must support automatic startup and encrypted migration to a new Windows installation.
- Reliability, recoverability, security, and ease of use take precedence over adding superficial UI features.

## 2. Product goals

1. Manage multiple InstaBox workspaces concurrently without CLI account switching.
2. Show accurate provider-backed machine state and clearly label locally calculated or uncertain information.
3. Make pause/resume operations safe, auditable, and recoverable after application or network failure.
4. Make SSH connection setup simple and reliable through memorable aliases.
5. Display provider runtime limits and cooldowns, and support a user-armed, one-shot SSH connection attempt after a provider-confirmed cooldown expires.
6. Support recurring operational schedules without circumventing provider plan, idle-suspension, maximum-runtime, or cooldown restrictions.
7. Protect API credentials, SSH private keys, backups, and diagnostic data.
8. Allow a user to reinstall Windows or move to another PC without manually rebuilding their account and VPS configuration.
9. Provide a polished, accessible, DPI-aware Windows interface while keeping the application lightweight and portable.

## 3. Product principles and non-goals

### 3.1 Principles

- **Provider truth first:** provider API state and provider timestamps outrank local estimates.
- **Account isolation:** every machine, credential, operation, schedule, SSH key, and log entry belongs to an explicit workspace identity.
- **No blind retries:** ambiguous lifecycle submissions must be reconciled, not replayed.
- **Explicit action, always-ready controls:** the desktop GUI enables live lifecycle authorization at startup and after restore; this does not submit a command by itself. Manual actions require confirmation, schedules require full precondition checks, and interrupted operations are never replayed.
- **No invented inventory:** an empty account must display an empty state, not fictional VPS machines.
- **Transparent uncertainty:** stale, missing, estimated, or unverified values must be labelled.
- **Recoverability:** important state changes and backups must be durable and auditable.
- **Portable operation:** the release EXE should not require Go, Rust, Visual Studio, Node.js, Python, or a separate database server.

### 3.2 Non-goals

- Bypassing InstaBox plan restrictions, idle suspension, runtime limits, or cooldowns.
- Generating artificial network activity, keepalives, or repeated pause/resume cycles to extend runtime.
- Replacing the official InstaBox control plane or SSH gateway.
- Managing unrelated personal SSH identities or rewriting unmanaged OpenSSH configuration blocks.
- Claiming provider metrics or cooldown data that the provider API does not supply.

## 4. Current baseline and status interpretation

The v0.9.1 package documents the following implementation status. “Implemented in source” is not equivalent to verified against a live InstaBox account or tested on every supported Windows configuration.

| Area | v0.9.1 documented status | Required release evidence |
|---|---|---|
| Multi-account API identity/isolation | Implemented | Live tests with at least two workspaces |
| Real inventory and pagination | Implemented | Empty-account and pagination acceptance tests |
| Monitoring/adaptive backoff | Implemented | Rate-limit and stale-data tests |
| Provider metrics and workspace usage | Implemented in source | Live response-shape acceptance |
| Runtime tracking | Implemented | Restart, gap, and state-transition tests |
| Provider cooldown manager | Implemented in source | Live cooldown and 409 response acceptance |
| Pause/resume operation queue | Implemented in source | Live lifecycle and uncertain-submission tests |
| Direct API SSH aliases/certificates | Implemented in source | Live certificate issuance and SSH connection test |
| One-shot post-cooldown SSH attempt | Implemented in source | Live cooldown expiry and connection test |
| One-time/daily/weekly schedules | Implemented/in source | Windows restart, DST, and missed-run acceptance |
| Tray and notifications | Implemented/partial | Physical Windows interaction tests |
| Windows startup | Implemented in v0.9.1 | Sign-in, disable, path-change, and start-minimized tests |
| Encrypted full migration backup | Implemented in source | Physical export/import and secret-restoration tests |
| Windows service/Named Pipe IPC | Not implemented | Separate threat model and design approval |
| 72-hour soak/performance targets | Not verified | Measured Windows test report |

## 5. Functional requirements

Priority definitions: **P0** = release-critical reliability/security; **P1** = core product usability; **P2** = advanced capability; **P3** = optional future enhancement.

### 5.1 Account management and authentication

#### REQ-ACC-001 — Independent multi-workspace accounts (P0)
- Support multiple InstaBox API credentials simultaneously on one computer.
- Each workspace must have its own API client, credential reference, request queue, rate-limit state, sync status, and error state.
- API requests must always use the credential associated with the selected workspace.
- The application must not read, change, or depend on the global InstaBox CLI login.
- The UI must display a clear workspace identity on every machine detail, operation, schedule, and SSH alias.

**Acceptance criteria**
- Two workspaces can sync concurrently without changing CLI authentication.
- Identical machine IDs in different workspaces are treated as distinct resources.
- A failed credential for one workspace does not block another workspace.
- Logs and operation records identify the workspace without exposing its API key.

#### REQ-ACC-002 — Credential lifecycle (P0)
- Add, validate, rename, replace, disable, enable, sync, and remove account credentials.
- Store API keys in Windows Credential Manager, not SQLite or plaintext configuration files.
- Show the last successful validation and required scopes where the API exposes them.
- Warn before removing a workspace that still has schedules, aliases, or pending operations.
- Credential replacement must invalidate cached authorization and trigger a fresh account sync.

#### REQ-ACC-003 — Workspace isolation (P0)
- All database relations for machines, operations, runtime, schedules, SSH aliases, and usage must include a stable workspace/account key.
- Every destructive operation must revalidate that the selected machine belongs to the selected workspace.
- Bulk selection must not silently cross workspace boundaries; cross-workspace bulk actions require an explicit review screen.

### 5.2 VPS inventory and details

#### REQ-VPS-001 — Provider-only inventory (P0)
- Populate the production inventory only from successful provider API responses.
- Never create fictional/demo VPS records during normal startup, database migration, or empty-account handling.
- An empty inventory must show a helpful “No VPS found” state and an account connection/sync action.
- Demo data, if ever provided for UI previews, must be explicitly opt-in, visibly labelled, and stored separately from production inventory.

#### REQ-VPS-002 — Inventory synchronization (P0)
- Support provider pagination and account-specific synchronization.
- Record last successful sync time, last attempted sync time, and stale age.
- Preserve last known data during temporary API outages but mark it stale; do not present stale data as live.
- Reconcile provider deletions and missing machines without silently deleting user-created tags, aliases, or historical records.

#### REQ-VPS-003 — Machine detail view (P1)
- Show provider machine name/ID, workspace, region/location if supplied, lifecycle state, created/updated timestamps if supplied, runtime/cooldown metadata if supplied, resource metrics if supplied, SSH alias, and recent operations.
- Clearly distinguish provider fields from local labels, tags, and derived calculations.
- Provide copy actions for machine ID, SSH alias, and connection command.

#### REQ-VPS-004 — Search, filters, groups, and tags (P1)
- Search by provider name, ID, alias, account, and user-defined tag.
- Support favorites, groups, tags, and saved views.
- Filters must include workspace, provider state, stale/healthy status, region if available, cooldown, pending operation, and SSH readiness.
- Saved views must persist across restarts and be included in migration backup.

### 5.3 Lifecycle operations and recovery

#### REQ-OPS-001 — Pause/resume controls (P0)
- Support individual pause/resume and reviewed bulk operations.
- Display the expected target state and selected machine count before bulk submission.
- Live lifecycle authorization is enabled automatically for each GUI session and after successful restore; no separate enable/disable switch is presented.
- Manual pause/resume actions still require a confirmation dialog and freshly verified provider state.
- Saved schedules are treated as explicit user instructions and may execute only at their configured due time after all workspace, machine, pending-operation, rate-limit and cooldown checks.
- Startup must never replay interrupted, ambiguous or pending operations; recovery remains read-only.
- Prevent conflicting operations for the same workspace/machine while an operation is pending or ambiguous.

#### REQ-OPS-002 — Durable operation state machine (P0)
- Persist each operation before sending the provider request.
- Store workspace, machine ID, action, idempotency key where supported, provider operation ID, submission time, response, last poll time, and terminal result.
- Distinguish queued, validating, submitting, accepted, waiting, verifying, succeeded, failed, cancelled, and uncertain states.
- A successful HTTP submission must not be presented as a successful machine state transition until the provider state is verified.

#### REQ-OPS-003 — Restart reconciliation (P0)
- On startup, query provider status for every non-terminal operation with a known provider operation ID.
- For ambiguous submissions without a provider operation ID, reconcile machine state and provider operation history where available.
- Never replay a pause/resume request solely because the application restarted or timed out.
- Keep unresolved operations locked and visible until reconciled or explicitly resolved by the user.
- Write an audit event for every recovery decision.

#### REQ-OPS-004 — API retry and rate-limit safety (P0)
- Maintain rate-limit and backoff state independently per workspace.
- Honor provider `Retry-After`, structured retry metadata, and cooldown information.
- Use bounded exponential backoff with jitter for safe/idempotent reads.
- Do not automatically retry non-idempotent lifecycle submissions unless the provider explicitly supports a stable idempotency key and the same key is reused.
- Display rate-limited and degraded account states without blocking unrelated workspaces.

#### REQ-OPS-005 — Operation history and audit (P1)
- Provide searchable history by account, machine, action, date, and result.
- Show request accepted time separately from final provider-state confirmation time.
- Allow export of redacted operation history.
- Audit records must not contain API tokens, private keys, or full certificate contents.

### 5.4 Runtime, plan limits, and cooldown

#### REQ-RUN-001 — Accurate runtime accounting (P0)
- Track observed running intervals per workspace and machine.
- Preserve cumulative runtime history across pause/resume and application restarts.
- Mark intervals with missing observations as uncertain rather than assuming the machine remained running or stopped.
- Keep locally accumulated runtime separate from provider-reported run duration and plan allowance.

#### REQ-RUN-002 — Provider-authoritative runtime limit (P0)
- Use provider-reported runtime start, maximum runtime, remaining time, or expiry fields when available.
- Do not hard-code a universal 120-minute limit or assume every run receives the same allowance.
- If runtime metadata is absent, show “Not provided by provider”; do not fabricate a countdown.
- Display the plan/limit source and the timestamp of the last provider update.

#### REQ-COOL-001 — Cooldown detection and display (P0)
- Detect cooldown only from provider-supplied `cooldownUntil`, structured cooldown errors, or explicit retry metadata.
- Support provider response forms documented by the current API contract, including relevant 409 cooldown responses and `Retry-After` where applicable.
- Display local-time expiry, remaining countdown, source, and last verification time.
- If the provider gives only a relative retry interval, calculate an expiry from the response receipt time and label it accordingly.
- If no reliable value exists, display “Cooldown unknown” and do not guess.

#### REQ-COOL-002 — Cooldown guard (P0)
- Block manual Resume submissions while a provider-confirmed cooldown is active.
- Recheck provider state immediately before a resume attempt after the displayed cooldown expires.
- Treat provider rejection as authoritative and update the cooldown state from the returned metadata.

#### REQ-COOL-003 — One-shot automatic SSH connection (P1)
- Allow the user to arm a one-shot SSH connection attempt for a selected machine after a provider-confirmed cooldown expires.
- At expiry, recheck provider availability, refresh the account-scoped short-lived SSH certificate, and make one SSH terminal attempt.
- Do not issue a Resume API request as part of this feature unless a separately documented, provider-compliant workflow is explicitly approved.
- Do not loop retries, automatically re-arm, send artificial activity, or use repeated pause/resume cycles to extend runtime.
- The user must re-arm for a subsequent cooldown.
- Log the arm time, provider cooldown source, certificate result, and connection-attempt result.

#### REQ-COOL-004 — Notifications (P1)
- Notify on cooldown start, configurable pre-expiry warning, expiry, failed certificate refresh, and failed SSH launch.
- Notifications must identify the workspace and machine alias without exposing credentials.
- Notification preferences must be configurable per event and included in backup.

### 5.5 SSH alias and certificate management

#### REQ-SSH-001 — Alias management (P0)
- Let users assign a memorable SSH alias independently of the provider machine name.
- Support examples such as `ssh myvps1`.
- Detect alias collisions before writing configuration.
- Preserve all unmanaged OpenSSH configuration content.
- Update only application-managed host blocks and keep a reversible mapping to workspace and machine ID.

#### REQ-SSH-002 — Direct account-scoped certificate issuance (P0)
- Obtain SSH certificates using the official InstaBox API and the correct workspace API key.
- Do not rely on the global InstaBox CLI session or switch CLI accounts.
- Maintain an account-scoped SSH key pair per machine or per configured identity according to the provider's supported contract.
- Store private keys in user-protected files with restrictive Windows ACLs; store API keys in Credential Manager.
- Store certificate expiry and host CA trust data, but treat short-lived certificates as renewable state rather than long-term backup data.

#### REQ-SSH-003 — Certificate renewal (P0)
- Refresh certificates after a provider-verified resume or externally observed PAUSED → RUNNING transition where required.
- Refresh before expiry when the provider workflow allows it and the user requests a connection.
- Never claim a certificate is valid merely because a refresh request was submitted; validate response and expiry.

#### REQ-SSH-004 — SSH diagnostics (P1)
- Test alias resolution, executable availability, key file existence/permissions, gateway DNS/reachability, certificate expiry, and host-CA trust separately.
- Explain `Permission denied (publickey)` with safe next steps, including checking workspace identity, key selection, and certificate validity.
- Provide a redacted diagnostic bundle.
- Never display or log private key material, API keys, or complete certificate bodies.

#### REQ-SSH-005 — OpenSSH integration (P1)
- Detect Windows OpenSSH Client and show installation guidance if unavailable.
- Support custom SSH executable path if needed.
- Provide “Copy command”, “Open terminal”, and “Test connection” actions.
- Do not overwrite unrelated personal SSH settings or host entries.

### 5.6 Monitoring and workspace usage

#### REQ-MON-001 — Provider resource metrics (P1)
- Display CPU, memory, disk, network, and I/O metrics only when the provider actually supplies them.
- Show units, sample timestamp, interval, and source.
- Do not synthesize metrics or interpolate missing provider samples as if they were measured values.
- Provide time ranges supported by the provider response.

#### REQ-MON-002 — Fleet health center (P1)
- Summarize account connectivity, last sync, stale inventory, pending operations, cooldowns, certificate expiry, and machine health.
- Provide account and machine drill-down.
- Distinguish healthy, degraded, stale, unknown, and provider-reported error states.

#### REQ-MON-003 — Threshold alerts (P2)
- Allow configurable thresholds only for provider-supported metrics.
- Support sustained-duration thresholds to reduce transient noise.
- Support per-workspace notification controls and quiet hours.

#### REQ-USAGE-001 — Workspace usage (P1)
- Show provider-reported machine, snapshot, storage, and quota usage where available.
- Display used amount, limit, remaining amount, unit, and sample time when supplied.
- Mark missing quota limits as unavailable, not unlimited.
- Avoid financial/cost estimates unless the provider exposes authoritative pricing data.

### 5.7 Scheduling and automation

#### REQ-AUTO-001 — Persistent schedules (P0)
- Support one-time, daily, and weekly schedules with IANA time zones.
- Persist next-run timestamps and schedule execution history.
- Define explicit daylight-saving behavior for skipped or repeated local times.
- On restart, detect missed schedules and apply a user-configured policy: skip, ask, or run once only if still valid and provider-compliant.

#### REQ-AUTO-002 — Dry-run preview (P1)
- Show target machines, workspace, action, next run, local time, provider state, cooldown, and expected effect before enabling a schedule.
- Warn about conflicting schedules and pending operations.
- Provide a test/preview mode that performs no provider writes.

#### REQ-AUTO-003 — Global automation controls (P1)
- Provide a global pause switch and per-schedule enable/disable.
- Disabling automation must not cancel an already submitted provider operation; show that operation separately.
- Record every scheduled action and its result.
- Never create recurring schedules whose purpose is to evade provider runtime, idle-suspension, plan, or cooldown limits.

#### REQ-AUTO-004 — Safe schedule execution (P0)
- Revalidate workspace credential, machine identity, current provider state, cooldown, and operation lock immediately before execution.
- Skip and explain an action when preconditions are not satisfied.
- Do not automatically retry uncertain lifecycle submissions.

### 5.8 Backup, restore, and migration

#### REQ-BACKUP-001 — Full encrypted migration backup (P0)
- Export a single versioned `.ibccbackup` file.
- Include account/workspace metadata, API keys, real VPS settings, user aliases/tags/groups, SSH key pairs, runtime history, operation history, schedules, preferences, startup settings, and saved views.
- Do not include short-lived SSH certificates; regenerate them after restore.
- Do not include unrelated personal SSH keys or unmanaged OpenSSH configuration blocks.
- Require a passphrase of at least 12 characters.
- Use authenticated encryption. The v0.9.0 baseline documents PBKDF2-HMAC-SHA256 with 600,000 rounds and AES-256-GCM; any KDF change must be versioned and security-reviewed.

#### REQ-BACKUP-002 — Export verification (P0)
- Verify the written backup by reopening and authenticating it before reporting success.
- Display backup timestamp, application/schema version, account count, machine count, SSH identity count, and schedule count.
- Refuse to claim a full backup if required secrets are missing or inaccessible.
- Never destroy or overwrite the last known-good backup when a new export fails.

#### REQ-BACKUP-003 — Restore preview and rollback (P0)
- Preview the backup contents and compatibility before modifying current state.
- Create a safety backup of the current database and secrets before import.
- Validate authentication tag, schema version, data integrity, and required secret entries before applying.
- Restore transactionally; on failure, roll back and preserve the original state.
- Restore API keys into the new Windows Credential Manager and private keys into the new user profile with restrictive ACLs.
- Mark restored provider machine states as uncertain until a fresh provider sync.
- Rebuild only InstaBox-managed SSH host blocks and regenerate short-lived certificates.
- Report items that could not be restored instead of silently skipping them.

#### REQ-BACKUP-004 — Backup policy (P1)
- Support manual backup and optional reminder/automatic local backup.
- Allow the user to choose a protected backup location.
- Warn if the backup is stored on the same physical drive as the application data.
- Provide backup history and last verified backup time.

### 5.9 Windows startup, tray, and lifecycle

#### REQ-START-001 — Run at Windows startup (implemented in v0.9.1)
- Register/unregister only for the current user through `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`.
- Do not require administrator privileges or write to HKLM.
- Support optional start minimized to tray.
- The GUI enables live lifecycle authorization automatically at startup as a user-requested product behavior.
- Startup must never replay interrupted, ambiguous or pending lifecycle operations. Only previously configured schedules may execute at their configured due time after full precondition checks; missed runs are skipped according to policy.
- Include startup preferences in encrypted migration backup and restore.
- Detect when the EXE has moved and guide the user to refresh the startup registration.

#### REQ-TRAY-001 — System tray behavior (P1)
- Provide Open, Sync now, Pause automations, Settings, and Exit actions where appropriate.
- Distinguish closing the window from exiting the process.
- Show a clear tray status for monitoring, degraded connection, pending operation, or cooldown event.
- Do not place destructive actions in a single-click tray menu without confirmation.

#### REQ-SVC-001 — Optional Windows service (P3)
- Consider only after a documented threat model and service/UI IPC design.
- Use authenticated, ACL-restricted Named Pipes; never expose an unauthenticated local control endpoint.
- Separate UI exit from service stop and provide explicit service status and recovery controls.
- Do not require service installation for the portable desktop application's normal use.

### 5.10 User interface and accessibility

#### REQ-UI-001 — Modern Windows desktop experience (P1)
- Maintain a consistent visual design system: typography, spacing, colors, iconography, controls, status indicators, and empty/error/loading states.
- Use a clear navigation hierarchy: Overview, VPS, Accounts, SSH, Monitoring, Automation, Operations, Activity, and Settings.
- Prioritize the user's common tasks: connect account, find machine, pause/resume, connect via SSH, inspect cooldown, and export backup.
- Avoid decorative controls that do not perform a real action. Every visible button must have a defined behavior and error state.

#### REQ-UI-002 — DPI and responsive layout (P1)
- Respect Windows DPI scaling and per-monitor DPI changes.
- Support common display scale factors and small laptop resolutions without clipping controls.
- Reflow or scroll dense tables and forms rather than hiding actions.
- Preserve manual application scale preference while allowing automatic DPI adaptation.
- Test window resize, maximize, restore, and moving between monitors with different scale factors.

#### REQ-UI-003 — Accessibility and keyboard use (P1)
- Provide keyboard navigation, visible focus, sensible tab order, and shortcuts for common actions.
- Do not rely on color alone for status.
- Use readable text sizes and adequate contrast in dark and light themes.
- Provide tooltips for icons whose meaning is not obvious.
- Support high-contrast Windows settings where practical.

#### REQ-UI-004 — Empty, loading, error, and stale states (P0)
- Every data-driven page must distinguish loading, empty, stale, offline, permission denied, rate limited, and provider error states.
- Empty states must offer a relevant next step and must never insert sample data into production records.
- Long operations must show progress and allow safe cancellation where cancellation is supported.

### 5.11 Diagnostics, updates, and support

#### REQ-DIAG-001 — Redacted diagnostics (P1)
- Provide an exportable diagnostic bundle with application version, OS version, database schema version, workspace labels, sync timestamps, operation IDs, and redacted errors.
- Exclude API keys, private keys, complete certificates, passwords, and personal file contents.
- Allow the user to preview the bundle before export.

#### REQ-UPD-001 — Signed update channel (P2)
- Check a published release manifest over HTTPS.
- Verify manifest signature and executable signature before offering an update.
- Show current/new version, release notes, SHA-256, and update source.
- Never silently replace the running executable.
- Preserve database and migration backup compatibility across upgrades.

## 6. Security requirements

- API keys must remain in Windows Credential Manager.
- SSH private keys must have restrictive user-only ACLs.
- Secrets must never be logged, included in crash dumps, or displayed in diagnostic exports.
- Full migration backups must use authenticated encryption and versioned metadata.
- Backup passphrases must never be stored alongside the backup.
- Restored credentials must be validated independently per workspace before any lifecycle action is accepted. The GUI may display live-write authorization as enabled while provider states remain uncertain; operation guards must reject actions until credentials and machine state are freshly verified.
- The GUI enables live-write authorization on startup and after successful restore. This authorization does not itself submit a lifecycle request. Manual actions remain confirmation-gated, scheduled actions require a saved schedule and full precondition checks, and interrupted operations are always reconciled read-only without blind replay.
- Any future background service must use least privilege and ACL-restricted IPC.
- Security-sensitive operations must be auditable without recording secret values.

## 7. Non-functional requirements

### 7.1 Performance and scale

The initial product target is 100 VPS across 10 workspaces in normal use, with a stress target of 250 VPS across 20 workspaces. These are targets to validate, not claims of measured performance.

- Monitoring must use bounded concurrency and per-workspace rate limits.
- UI interactions must remain responsive during sync and background operations.
- Large inventories must use incremental updates and efficient filtering.
- Memory, CPU, startup time, and executable size must be measured on Windows 11 before release claims are made.
- The app must not poll more frequently than provider limits allow.

### 7.2 Reliability

- Database writes must be transactional where multiple related records change.
- Critical operations and schedules must survive application restart.
- The application must tolerate temporary network loss, provider errors, and Windows sleep/resume.
- A 72-hour soak test is required before production-ready status.
- Crash recovery must not duplicate lifecycle operations.

### 7.3 Compatibility and portability

- Primary target: Windows 11 x64.
- Release should be a portable EXE with no separate language runtime or database server requirement.
- Go build should use `GOOS=windows`, `GOARCH=amd64`, and `CGO_ENABLED=0` unless a reviewed dependency requires otherwise.
- Windows OpenSSH Client is required only for SSH terminal functionality.
- Database and backup schema versions must support explicit migrations and rollback-safe upgrades.

## 8. Release quality gates

A release must not be called production-ready until all applicable gates pass:

1. Unit tests and race tests pass.
2. Windows x64 build succeeds and the executable SHA-256 is recorded.
3. Static analysis and dependency vulnerability review pass.
4. Database migration tests cover upgrade from the previous supported release.
5. Encrypted backup round-trip tests cover valid, wrong-passphrase, corrupted, incomplete-secret, and interrupted-restore cases.
6. API contract tests use sanitized fixtures and mock servers.
7. Live acceptance tests on a dedicated test workspace verify multi-account isolation, inventory pagination, pause/resume, operation reconciliation, cooldown parsing, SSH certificate issuance, and SSH connection.
8. Windows 11 acceptance tests verify startup, tray, notifications, DPI, window resizing, OpenSSH permissions, update, backup, and restore.
9. A 72-hour soak test validates monitoring stability, memory growth, rate-limit handling, and recovery after network interruption.
10. No unresolved critical/high security issue remains.

## 9. Proposed development roadmap

| Release | Scope | Exit criteria |
|---|---|---|
| v0.9.1 | Windows startup and existing migration/backup baseline | Existing behavior retained; Windows sign-in acceptance |
| v0.9.2 | Operation reconciliation, rate-limit policy, backup verification and restore preview | Restart recovery and backup failure tests pass |
| v0.9.3 | Fleet health center, SSH diagnostics, groups/tags/saved views | Live multi-workspace usability acceptance |
| v0.9.4 | Automation dry-run, global pause, notification rules, redacted diagnostics | DST, missed-run and safe-execution tests pass |
| v0.9.5 | Signed update channel and security hardening | Signature verification and rollback tests pass |
| v0.9.6 | Performance, accessibility, DPI and 72-hour stability | Measured Windows test report |
| v1.0.0 | Production release candidate | All release quality gates satisfied |

A Windows service is deliberately deferred beyond v1.0 unless a concrete requirement justifies its additional security and operational complexity.

## 10. Definition of done for each requirement

A requirement is complete only when:

- Its behavior is implemented in the application, not merely represented by a UI control.
- Success, failure, timeout, offline, stale, and permission-denied paths are handled.
- Data is persisted and migrated where applicable.
- Secrets are protected and logs are redacted.
- Unit/integration tests cover the behavior.
- Windows acceptance evidence exists for Windows-specific functionality.
- Documentation explains configuration, limitations, and recovery.
- The feature does not violate provider limits or weaken account isolation.

---

## Appendix A — Existing roadmap requirements retained

The following requirements from the v0.9.1 Product Improvement Requirements roadmap are retained and expanded in this specification:

- REQ-START-001 — Run at Windows startup.
- REQ-REC-001 — Operation reconciliation after restart.
- REQ-API-001 — Per-workspace rate-limit and retry policy.
- REQ-BACKUP-001 — Verified migration backup.
- REQ-OBS-001 — Fleet health center.
- REQ-OBS-002 — Alert thresholds.
- REQ-SSH-001 — SSH diagnostics.
- REQ-UX-001 — Saved views and VPS organization.
- REQ-AUTO-001 — Safe automation controls.
- REQ-SEC-001 — Signed update channel.
- REQ-SEC-002 — Secret hygiene.
- REQ-SVC-001 — Optional background service.

## Appendix B — Provider contract discipline

Provider API field names, endpoint paths, scopes, cooldown semantics, and operation states must be taken from the current official InstaBox API documentation or verified live responses. If the provider does not expose a value, the application must show it as unavailable rather than infer or fabricate it. Changes to the provider contract require updated fixtures, contract tests, and acceptance evidence.


## v1.0.1 amendments — UI and live-write behavior

The v1.0.1 maintenance release clarifies and supersedes the v1.0.0 live-write startup defaults: live lifecycle controls are enabled automatically at every GUI launch and after successful restore. The separate top-bar enable/disable control is removed. Manual pause/resume actions remain confirmation-gated; no interrupted operation is ever replayed at startup.

The UI must use a consistent design system across every page: shared panel/button/input/status styles, visible navigation labels, neutral initial keyboard focus, keyboard focus decorations drawn behind text, responsive widths, explicit empty/loading/error/stale states, and DPI-aware sizing. Workspace Usage must display account connection state, not-loaded/loading/error/populated states, provider sample values only, and clear refresh actions.

The initial screenshot review found a concrete sidebar rendering defect: the keyboard-focus rectangle was painted after the first navigation label and obscured it. v1.0.1 fixes the draw order and starts with no focused control until the user presses Tab.


## v1.0.2 amendments — icon and text alignment

The v1.0.2 maintenance release standardizes the rendering contract for icon/text pairs in the native Win32/GDI interface.

- Every Segoe MDL2 icon must be drawn inside an explicit logical slot with the same vertical bounds as the text it accompanies.
- Icon slots must use horizontal and vertical centering, rather than relying on a font-size-derived rectangle that shifts the icon baseline.
- Icon font size must be constrained by the available slot height to prevent clipping in compact layouts and high-DPI configurations.
- Navigation icons, page-title icons, workspace identity icons, cooldown/notice icons, SSH setup icons and machine-row icons must follow the same alignment rule.
- The implementation must preserve existing keyboard focus, responsive navigation, dark/light/high-contrast palettes, live-write startup authorization and VPS operation behavior.
