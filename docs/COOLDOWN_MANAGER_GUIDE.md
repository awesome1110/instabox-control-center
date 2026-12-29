# Runtime cooldown manager — v0.8.0

## What it does

The Runtime & cooldown page displays the provider's cooldown expiry when InstaBox supplies `cooldownUntil` in machine data or returns `409 machine_cooldown` with an explicit `cooldownUntil`, `retryAfterSeconds`, or `Retry-After` value. The application does not invent a cooldown length.

The provider's Free-plan run cap starts at 120 minutes and may grow with actual use up to 480 minutes. The provider-reported cooldown timestamp is authoritative; do not assume every run lasts exactly two hours.

## Enable one-shot automatic SSH reconnect

1. Connect the workspace in Accounts.
2. Generate an SSH alias for the VPS in SSH aliases (for example `myvps1`).
3. Open Runtime & cooldown.
4. Select **Arm for next cooldown**. If a cooldown is already active, choose **Auto-connect SSH when ready**.
5. Keep Control Center running in the system tray. The countdown is persisted, so it survives an application restart.
6. When the provider cooldown expires, the app refreshes the workspace-specific SSH certificate with a requested 24-hour lifetime and opens one terminal running `ssh myvps1`.

This is a one-shot user-requested connection. The app does not call the Resume API, send pings, create artificial activity, or retry in a loop. Whether an SSH connection wakes a paused machine after the cooldown is controlled by InstaBox. Re-arm manually for a later cooldown.

## If cooldown metadata is missing

The page shows that no provider cooldown is currently reported. If a manual Resume request receives `409 machine_cooldown`, the application stores the provider's explicit retry information and shows the countdown. If neither an expiry nor a retry-after value is supplied, the application reports that the expiry is unknown and does not guess.

## Plan and terms safeguards

Do not use repeated pause/resume cycles, artificial pings, activity leases or other mechanisms to bypass InstaBox idle suspension or maximum-runtime limits. The application blocks Resume while a known cooldown is active. Automatic reconnect is only a single SSH attempt after the provider-reported cooldown ends; it does not issue a Resume API operation.

## Always-on machines

On the Runtime & cooldown page, **Mark always-on** flags a real VPS that should keep running. The app does not stop InstaBox from pausing it. It follows the provider's own limits:

- It acts only when the machine is freshly verified `PAUSED`, has been paused for at least 2 minutes, and the provider-reported cooldown has ended (it never resumes during a cooldown).
- It sends a single Resume request, at most once every 5 minutes. After 3 attempts that do not reach `RUNNING`, always-on turns itself off.
- It never pauses and resumes a running machine to extend a run, and it sends no pings or artificial activity. The maximum runtime and idle suspension still apply.
- It needs live writes enabled for the session and global automation not paused. The flag is cleared on backup restore, so it must be re-enabled.

Check InstaBox's current terms of service yourself to confirm that automatic resume after cooldown is allowed on your plan. Turn always-on off if it is not.

### Always-on dry run

After marking a machine always-on, **Switch to dry run** runs every check but never sends a Resume request. When the machine is `PAUSED`, settled and past its cooldown, the Events log records once per pause: "DRY RUN · PROVIDER COOLDOWN CLEAR · WOULD SEND RESUME NOW (NOTHING SENT)". Dry run does not count toward the 3-attempt cap and does not need live writes. **Switch to live** enables real resumes; disabling always-on also clears dry run.
