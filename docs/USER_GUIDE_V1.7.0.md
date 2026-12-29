# InstaBox Control Center v1.7.0 — User Guide

## Run local system preflight

1. Open **Diagnostics & updates**.
2. Select **Run local checks**.
3. Review the pass, warning and failure counts and each check detail.

The preflight report checks:
- Whether the application data directory can create, sync and remove a temporary file.
- Whether the current application session reports a recent persistence error. This is not a full SQLite integrity check.
- Whether workspace and provider VPS identifiers/references are internally consistent.
- Whether enabled automations have valid targets, lifecycle actions, recurrence values and next-run timestamps.
- Whether any lifecycle operation has remained in a pending state for more than 30 minutes. This is a review warning, not an automatic retry.
- Whether Windows OpenSSH and the configured SSH config file are present.

Preflight is local and read-only. It does not contact InstaBox, inspect credential contents, change schedules, or pause/resume/reconnect VPS instances. A live provider check is still required to verify account connectivity and current provider state.

## Privacy-safe diagnostics v2

Use **Export redacted diagnostics** to create a local support JSON file. Version 2 anonymizes workspace labels and machine names, fingerprints local/provider operation identifiers, and redacts common credential patterns including emails, bearer tokens, JWT-like strings, GitHub/Slack tokens, AWS access-key IDs, quoted secret values, credential-bearing URLs and PEM blocks.

Always review the exported JSON before sharing it. Redaction is defense-in-depth, not a guarantee that every possible secret format is recognized.

## Preserved behavior

The v1.6.0 metrics monitor, CPU/memory insights, sample CSV export, foreground-only 30-second polling, no-wake behavior, 24-hour SSH certificate request, automation schedules, provider-authoritative cooldowns, encrypted backups and signed-update verification remain unchanged.
