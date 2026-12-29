# Implementation Status — v2.1.4

## Implemented
- New machine fields `AlwaysOn`, `AlwaysOnLastAttempt` and `AlwaysOnAttempts`.
- `Engine.SetAlwaysOn` toggles the flag for real machines only and records an event.
- `alwaysOnDueLocked`, called from `Engine.Tick`, applies the cooldown, 2-minute settle, 5-minute spacing, 3-attempt cap, account and rate-limit checks, and records each attempt.
- Due machines are resumed through the existing `queueAction` path, so all lifecycle safety checks still apply.
- Runtime & cooldown page shows **Mark always-on** / **Always-on: ON (disable)** with a confirmation dialog.
- Backup restore clears the always-on flag and counters.
- Cooldown manager guide gained an "Always-on machines" section.

## Automated validation
- Full Go unit tests, including `TestAlwaysOnResumesOnlyAfterCooldownAndCapsAttempts`.
- Go vet.
- Windows x64 GUI build and SHA-256 generation.

## External acceptance still required
- Live InstaBox machine: confirm the machine is resumed once after the real cooldown ends and not before.
- Confirm behavior on `409 machine_cooldown` and workspace rate limits.
- Confirm InstaBox's terms of service permit automatic resume after cooldown.
- Windows visual/DPI check of the new button, migration restore and a long stability soak.
