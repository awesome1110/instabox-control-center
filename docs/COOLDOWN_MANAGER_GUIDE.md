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
6. When the provider cooldown expires, the app refreshes the workspace-specific SSH certificate and opens one terminal running `ssh myvps1`.

This is a one-shot user-requested connection. The app does not call the Resume API, send pings, create artificial activity, or retry in a loop. Whether an SSH connection wakes a paused machine after the cooldown is controlled by InstaBox. Re-arm manually for a later cooldown.

## If cooldown metadata is missing

The page shows that no provider cooldown is currently reported. If a manual Resume request receives `409 machine_cooldown`, the application stores the provider's explicit retry information and shows the countdown. If neither an expiry nor a retry-after value is supplied, the application reports that the expiry is unknown and does not guess.

## Plan and terms safeguards

Do not use repeated pause/resume cycles, artificial pings, activity leases or other mechanisms to bypass InstaBox idle suspension or maximum-runtime limits. The application blocks Resume while a known cooldown is active. Automatic reconnect is only a single SSH attempt after the provider-reported cooldown ends; it does not issue a Resume API operation.
