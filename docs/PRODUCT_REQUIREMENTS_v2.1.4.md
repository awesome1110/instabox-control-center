# Product Requirements — InstaBox Control Center v2.1.4

## Goal

Let the user mark a real VPS as "always-on" so it is brought back automatically after InstaBox pauses it at its maximum runtime, using only the provider's own cooldown and runtime limits.

## Requirements

- Provide a per-machine **Mark always-on** toggle on the Runtime & cooldown page, available only for real (non-demo) machines, with a confirmation that states the safeguards.
- Resume only when the machine is freshly verified `PAUSED`, has been paused for at least 2 minutes, and the provider-reported cooldown (`cooldownUntil`) has ended or none is reported.
- Never submit Resume while a known cooldown is active; a `409 machine_cooldown` response is recorded as the new cooldown and is not retried early.
- Send at most one Resume request per attempt and at least 5 minutes apart.
- Disable always-on automatically after 3 consecutive attempts that do not reach `RUNNING`, and record an event. A `RUNNING` observation resets the counter.
- Never pause and resume a running machine to extend a run, and never send pings or artificial activity.
- Require live writes enabled for the session, global automation not paused, an enabled non-rate-limited workspace and an available account key.
- Clear the flag, attempt counter and last-attempt time on encrypted backup restore; the user must re-enable it.
- Record enable, disable, each attempt, non-submission and auto-disable as events.

## Acceptance criteria

- A machine in cooldown, one paused for less than 2 minutes, one not flagged and one already at the attempt cap are never resumed.
- A flagged, settled, cooled-down machine is resumed once; a second check 30 seconds later does not resume it again.
- A machine reaching the attempt cap has always-on turned off.
- Demo machines cannot be marked always-on.

## Out of scope

- Confirming InstaBox's terms of service. The user must verify that automatic resume after cooldown is permitted on their plan.
