# User Guide — InstaBox Control Center v1.4.0

## Automation Center

Open **Automation Center** in the sidebar. The page shows active, paused and completed schedules, missed runs and schedules needing review.

### Global pause

Use **GLOBAL AUTOMATION · ACTIVE/PAUSED** to stop or resume new scheduled dispatches across the application.

- Global pause does not pause or resume any VPS.
- It does not cancel a provider operation that has already been submitted.
- Due schedules are revalidated when automation resumes. Missed occurrences are skipped rather than replayed in a burst.

### Built-in templates

Select a synchronized, provider-backed VPS and choose a template:

| Template | Action | Local schedule |
|---|---|---|
| Weekday start | Resume | Monday–Friday, 09:00 |
| Weekday stop | Pause | Monday–Friday, 18:00 |
| Daily start | Resume | Every day, 08:00 |
| Daily stop | Pause | Every day, 22:00 |

A template creates a saved recurring schedule. It does not immediately pause or resume the VPS. The application displays a preview and asks for confirmation. Current provider state, workspace access, cooldown, rate limit and pending-operation checks must pass before the schedule can be created.

### Custom schedules

Use the custom schedule panel to enter a local time, IANA time zone and weekdays for a daily or weekly pause/resume schedule. The **Pause in 1 minute** and **Resume in 1 minute** shortcuts create confirmed one-time schedules. One-time, daily and weekly scheduling remain available.

Every due action is revalidated against the latest known provider state, workspace credential availability, provider rate limit, cooldown, pending operations and session live-write authorization. A scheduled action never bypasses InstaBox runtime, idle or cooldown limits.

### Pause, resume and cancel an individual schedule

- **Pause** temporarily suspends one schedule without deleting it.
- **Resume** recalculates the next future occurrence for a recurring schedule. It does not replay missed occurrences.
- An expired one-time schedule resumed after its due time is closed as missed and is not replayed.
- **Cancel** permanently disables that saved schedule. It does not cancel a lifecycle operation already submitted to InstaBox.
- A schedule cannot be modified while its dispatch is in progress.

### Schedule conflicts

The app prevents duplicate or opposing schedules for the same VPS at the same wall-clock time. Daily schedules are treated as overlapping weekly schedules on matching weekdays. Paused/cancelled schedules do not reserve a time slot, but resuming a paused schedule checks for conflicts again.

## Automation History

Open **Automation History** to review schedule creation, pause/resume, dispatch, queue, provider completion, missed, skipped, failed and recovery events. Events are newest first and can be searched by VPS, task ID, action or result.

Choose **Export history CSV** to save the currently filtered event list. The export contains timestamps, task IDs, machine names, actions and results; it does not include API keys, private keys or SSH certificate contents.

## Restart and recovery behavior

Saved schedules and the global automation pause state are persisted. At application startup the app records a recovery summary.

- A missed occurrence outside the 30-second dispatch grace period is marked **MISSED · SKIPPED**.
- An interrupted one-time dispatch is marked **INTERRUPTED · NOT REPLAYED** and closed.
- A provider lifecycle operation that was already persisted is reconciled using read-only provider checks. Its non-idempotent POST is never blindly replayed.
- Recurring schedules keep their next planned occurrence; the application does not issue catch-up bursts.

If a task or operation needs review, inspect **Automation History** and **Operation queue**, then verify the VPS in the InstaBox provider dashboard before creating a replacement schedule.

## Preserved safeguards

Live lifecycle authorization is enabled on interactive GUI startup, but startup itself submits no lifecycle request. Manual pause/resume remains confirmation-gated. Provider-returned cooldown timestamps remain authoritative. The metrics monitor continues to poll only while the VPS Metrics page is active in the foreground and the selected VPS is RUNNING. SSH certificates are still requested for 24 hours (`ttlSeconds: 86400`), with the provider-returned expiry authoritative.

## Acceptance boundary

Automated tests and Windows x64 cross-compilation do not replace Windows visual/DPI testing, live InstaBox provider acceptance, clean-profile encrypted restore or the 72-hour soak. See `RELEASE_ACCEPTANCE_v1.4.0.md`.
