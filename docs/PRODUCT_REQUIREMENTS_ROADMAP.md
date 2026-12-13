# Product improvement requirements

This roadmap is a proposed product backlog. Statuses below distinguish source implementation from live-provider and physical-Windows acceptance.

## P0 — Reliability and recovery

### REQ-START-001 — Run at Windows startup (implemented in v0.9.1; physical acceptance pending)
- Per-user HKCU Run registration, optional start minimized, no administrator rights.
- Startup never enables live VPS writes.
- Include preference in encrypted migration backup.

### REQ-REC-001 — Operation reconciliation after restart (implemented in v0.9.2 source)
- Persist the lifecycle submission boundary before the provider POST.
- Resume only operations provably not yet submitted, after fresh provider-state validation.
- Reconcile ambiguous or previously submitted operations using read-only machine/operation queries.
- Never replay an ambiguous lifecycle POST after restart or timeout.
- Keep unresolved operations locked and visible; audit every recovery decision.

### REQ-API-001 — Per-workspace rate-limit and retry policy (implemented in v0.9.2 source)
- Maintain rate-limit state independently per workspace.
- Honor structured retry metadata and `Retry-After`.
- Use bounded backoff with jitter for retryable polling/reads.
- Hold only the affected workspace while unrelated accounts remain available.
- Never blindly retry lifecycle submissions.

### REQ-BACKUP-001 — Verified migration backup (implemented in v0.9.2 source)
- Authenticate/decrypt and validate the temporary backup before replacing the destination.
- Compare the decrypted payload with the export snapshot.
- Verify the promoted file before deleting the previous known-good file.
- Show restore preview and create encrypted plus SQLite safety copies before import.
- Abort import if a required safety copy cannot be verified.

## P1 — Operations and usability

### REQ-OBS-001 — Fleet health center
- Show account health, last successful sync, stale inventory age, pending operations, cooldowns and SSH certificate expiry.
- Distinguish provider facts from locally estimated values.
- Filter by account, region, status, tags and health.

### REQ-OBS-002 — Alert thresholds
- Configure thresholds only for provider-supplied metrics.
- Support sustained-duration thresholds and per-account notifications.

### REQ-SSH-001 — SSH diagnostics
- Test alias resolution, executable availability, key selection, certificate expiry, gateway reachability and host-CA validation separately.
- Provide redacted diagnostics; never disclose secrets.

### REQ-UX-001 — Saved views and VPS organization
- Add user tags, groups, favorites and saved filters.
- Preview bulk actions and preserve workspace identity in selectors.

### REQ-AUTO-001 — Safe automation controls
- Add dry-run previews, next-run display, execution history and global pause.
- Define missed-run policy and never bypass provider runtime/cooldown restrictions.

## P2 — Security and lifecycle

### REQ-SEC-001 — Signed update channel
- Verify a signed HTTPS release manifest and executable signature before offering updates.
- Show version, release notes and SHA-256; never silently replace the running executable.

### REQ-SEC-002 — Secret hygiene
- Keep API keys in Windows Credential Manager and private keys in user-protected files.
- Redact secrets from logs and diagnostics.

### REQ-SVC-001 — Optional background service
- Only after a threat model and service/UI IPC design are approved.
- Use authenticated, ACL-restricted Named Pipes; no unauthenticated local control endpoint.

## Quality gates for every release

- Unit and relevant race tests pass.
- Windows x64 build succeeds and executable hash is recorded.
- Database migration and encrypted backup round-trip/integrity tests pass.
- API contract tests use sanitized fixtures and mock servers.
- Real provider pause/resume, SSH and cooldown acceptance tests are run on a test workspace before claiming live verification.
- No release is production-ready until Windows GUI, startup, tray, DPI, upgrade and restore workflows have been tested on Windows 11.
