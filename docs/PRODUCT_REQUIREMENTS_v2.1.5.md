# Product Requirements — InstaBox Control Center v2.1.5

## Goal

Let the user rehearse always-on safely: a dry-run mode that runs every always-on check but never sends a Resume request.

## Requirements

- Always-on machines have a **Switch to dry run / Switch to live** toggle; dry run requires always-on to be enabled.
- In dry run, when the machine is verified `PAUSED`, has been paused at least 2 minutes and its provider cooldown has ended, record one event per pause: "DRY RUN · PROVIDER COOLDOWN CLEAR · WOULD SEND RESUME NOW (NOTHING SENT)".
- Dry run never submits a lifecycle request, never counts toward the 3-attempt cap, and works without live writes enabled.
- Switching modes resets the attempt counter and records an event. Disabling always-on, or restoring a backup, clears dry run.
- All v2.1.4 always-on safeguards continue to apply in live mode.

## Acceptance criteria

- A dry-run machine is never returned for resume, however many checks run.
- Repeated checks during one pause produce exactly one dry-run event and zero counted attempts.
