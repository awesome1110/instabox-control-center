# Changelog

## v0.8.0 — Provider runtime cooldown manager

- Added provider-reported `cooldownUntil` and optional maximum-run metadata parsing (top-level and nested runtime forms).
- Added `machine_cooldown` API error parsing for provider expiry and retry-after fields.
- Added persistent cooldown countdown state, start/end activity events and desktop notifications.
- Blocked Resume API submissions while a provider-reported cooldown remains active.
- Added one-shot per-machine auto-connect arming, including arming ahead of the next provider cooldown.
- When an armed cooldown expires, refreshes the account-scoped SSH certificate and opens one `ssh <alias>` terminal attempt. No Resume API call, artificial activity, repeated polling loop or automatic re-arming is used.
- Retained v0.7.0 multi-account, metrics, usage, SSH, runtime and schedule features.
