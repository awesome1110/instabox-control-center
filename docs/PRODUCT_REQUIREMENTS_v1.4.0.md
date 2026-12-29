# Product Requirements — v1.4.0 Advanced Automation Center

This addendum extends v1.3.0 and preserves all earlier requirements and operational safeguards.

## 1. Automation Center

- Replace the basic scheduled-task page with an Automation Center that summarizes active, paused, completed and attention-needed schedules.
- Keep the global automation pause persistent across restarts and visible in the Automation Center.
- Provide reusable built-in schedule presets:
  - Weekday start: Resume Monday–Friday at 09:00 local time.
  - Weekday stop: Pause Monday–Friday at 18:00 local time.
  - Daily start: Resume every day at 08:00 local time.
  - Daily stop: Pause every day at 22:00 local time.
- Presets only create saved schedules. They never trigger an immediate lifecycle action and always require a preview and explicit user confirmation.
- Preserve custom one-time, daily and weekly scheduling with IANA time zones and DST-aware occurrence calculation.
- Every execution must revalidate provider machine state, workspace credentials/enabled status, rate limits, cooldown, pending operations and session live-write authorization.

## 2. Per-schedule controls

- Allow an active schedule to be paused and resumed without deleting it.
- Pausing a schedule must prevent dispatch while preserving its definition.
- Resuming a recurring schedule must compute the next future wall-clock occurrence; it must not replay missed runs.
- Resuming an expired one-time schedule must close it as missed rather than replay it.
- Allow users to cancel an active or paused schedule. Cancellation does not cancel a provider operation that has already been submitted.
- Prevent changes to a schedule while its dispatch is in progress.

## 3. Conflict prevention

- Detect duplicate and opposing schedules for the same VPS and overlapping wall-clock occurrence.
- Detect recurring conflicts for the same time zone/time when daily schedules overlap weekly schedules or weekly weekday sets overlap.
- Detect one-time schedules scheduled within one minute of another one-time schedule for the same VPS.
- Paused/cancelled schedules do not reserve a time slot, but resuming a paused schedule must recheck conflicts.
- Enforce conflicts in the core engine, not only in the GUI.

## 4. Execution history and audit

- Add a dedicated Automation History page with search/filter and newest-first events.
- Correlate scheduled tasks to lifecycle operations and all resulting operation state transitions using a stable task ID.
- Persist task creation time, run count, missed-run count, last attempt, last completion result and last error.
- Show queue, provider completion, missed, skipped, failed, interrupted and recovery outcomes distinctly.
- Export filtered automation history to CSV with timestamp, task ID, machine, action and result.
- Never export API credentials, private keys, SSH certificates or other secrets.

## 5. Restart and failure recovery

- Persist all schedules, per-schedule pause state, run counters and last outcomes in the existing state store and encrypted migration backup.
- On startup, record an automation recovery summary and preserve the global automation pause state.
- If a one-time schedule was interrupted during dispatch, mark it `INTERRUPTED · NOT REPLAYED` and close it. Never replay it automatically.
- If a recurring schedule was interrupted before its provider operation was durably queued, keep its next planned occurrence and do not replay the previous occurrence.
- If a provider lifecycle operation was already persisted, recover it using the existing read-only operation reconciliation flow. Never blindly resubmit its non-idempotent lifecycle POST.
- Missed runs outside the existing 30-second dispatch grace period are skipped and audited. Do not create catch-up bursts.
- A global or per-schedule pause must prevent a due action from being submitted if the pause is applied before dispatch validation completes.

## 6. Preserved non-negotiable safeguards

- Provider-backed inventory only and per-workspace credential isolation.
- Live lifecycle authorization is enabled on interactive GUI startup, but startup itself sends no lifecycle write.
- Manual pause/resume remains confirmation-gated.
- Provider state must be fresh and verified before a lifecycle operation.
- Provider cooldown/runtime/idle limits are authoritative; automation cannot bypass them.
- No repeated pause/resume loops, artificial activity, automatic cooldown bypass or automatic SSH resume.
- Uncertain lifecycle submissions are reconciled read-only and never blindly replayed.
- Already-submitted operations are not cancelled by pausing automation.
- Existing metrics foreground-only polling, 24-hour SSH certificate request, encrypted backup/restore, startup settings, notifications, themes, DPI and signed-update safeguards remain unchanged.

## 7. Release exit criteria

- Unit tests cover template defaults, task pause/resume, one-time expiry while paused, schedule conflicts (including daily/weekly overlap), dispatch cancellation races, task/operation correlation, startup interruption recovery and missed-run behavior.
- `go test ./...` and `go vet -unsafeptr=false ./...` pass.
- Race tests for core, SSH diagnostics/config and metrics parsing pass where supported.
- Windows x64 GUI build and Windows x64 core test-binary cross-compilation pass.
- PE AMD64 and SHA-256 package verification pass.
- Windows visual/DPI/keyboard testing, live InstaBox lifecycle acceptance, encrypted backup restore and 72-hour stability soak remain external gates.
