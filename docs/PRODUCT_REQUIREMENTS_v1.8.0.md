# Product Requirements — v1.8.0 Operation Recovery & Provider Diagnostics

This addendum extends v1.7.0 and preserves all earlier product requirements and safeguards.

## 1. Operation queue workflow
- Provide status filters: All, Needs review, Active, Failed and Completed. Counts must be derived from the current local operation snapshot.
- Provide a dedicated search over VPS name, action, state, stored error text, category and next-step guidance. Search text is local only and is not sent to InstaBox.
- Keep the queue sorted by most recently updated operation.
- Display operation state, provider operation reference, last update time, concise explanation and a next-step recommendation.
- Use a consistent severity palette across success, information, warning and error states.
- Support Ctrl+F to focus the operation search.

## 2. Deterministic provider error guidance
- Classify persisted operation outcomes into human-readable categories: completed, in progress, taking longer than expected, provider cooldown, workspace rate limit, authentication, permission/scope, existing provider operation, VPS not found, request rejected, network outcome uncertain, provider service error and unclassified failure.
- Base classification only on the operation's persisted state and error text. Do not infer provider state, cooldown expiry, retry timing or machine readiness.
- For active operations older than five minutes, recommend checking the existing provider operation; do not create a new lifecycle request.
- For ambiguous, interrupted or timed-out operations, retain read-only reconciliation guidance and explicitly warn against replay.
- Do not show Check status for terminal failures where the engine rejects reconciliation. Do not claim that a new Pause/Resume action is safe without a fresh provider state check.
- Do not expose credentials or secret material in guidance.

## 3. Safety and non-goals
- No automatic retries or replay of Pause/Resume POST requests.
- No new provider polling, background monitoring, telemetry persistence or schema migration.
- Existing Check status and manual resolution behavior remains unchanged and provider-read validated.
- Search/filter state is transient UI state and is not persisted.

## 4. Compatibility and release gates
- Preserve multiple workspaces, VPS inventory, schedules/history, SSH settings, 24-hour certificate requests, resource alert thresholds, backups, themes, startup settings, signed-update verification, diagnostics v2 and foreground-only metrics polling.
- Tests cover each classification, age boundary, active/terminal action availability and safety wording.
- `go test ./...`, `go vet -unsafeptr=false ./...`, Windows x64 GUI build, PE AMD64 verification and SHA-256 sidecar verification are required. Run `go test -race ./...` where the environment supports it; report any incomplete run honestly.
- Windows visual/DPI/keyboard QA, live provider acceptance, encrypted backup restore and 72-hour stability remain external acceptance gates.
