# User Guide — v2.1.5 Always-On Dry Run

## Rehearse with dry run

1. Mark a VPS always-on (Runtime & cooldown page).
2. Click **Switch to dry run**. The toggle now reads "Always-on: DRY RUN".
3. Control Center applies all the always-on checks but sends nothing. When the VPS is paused, settled and past its cooldown, the Events log shows once per pause: "DRY RUN · PROVIDER COOLDOWN CLEAR · WOULD SEND RESUME NOW (NOTHING SENT)".
4. Click **Switch to live** to allow real resumes.

Dry run does not count toward the 3-attempt cap and works even when live writes are off. Disabling always-on or restoring a backup clears it.

## Keep a VPS running

1. Open **Runtime & cooldown** and find the VPS card.
2. Click **Mark always-on** and confirm.
3. Keep Control Center running (system tray is fine) with live writes enabled for the session.

When InstaBox pauses the VPS at its maximum runtime, Control Center waits until the provider-reported cooldown ends, then sends one Resume request. The button changes to **Always-on: ON (disable)**; click it to turn the feature off.

## Safeguards

- Never resumes during a known cooldown.
- Waits until the VPS has been `PAUSED` for at least 2 minutes.
- At most one attempt every 5 minutes; after 3 attempts that do not reach `RUNNING`, always-on turns itself off.
- Never pauses and resumes a running VPS to extend its run, and sends no pings or artificial activity. InstaBox's idle suspension and maximum-runtime limits still apply.
- Does nothing while global automation is paused or the workspace is rate-limited.
- Not available for demo machines.
- Cleared when you restore a backup; enable it again afterwards.

## Check the terms

Confirm in InstaBox's current terms of service that automatic resume after cooldown is allowed on your plan. Turn always-on off if it is not.

The Events log shows each enable, attempt, failure and auto-disable under "Always-on". The existing one-shot SSH auto-connect after cooldown still works as before; see the cooldown manager guide.
