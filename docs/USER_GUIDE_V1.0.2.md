# User Guide — v1.0.2

## Accounts and real inventory

Add each InstaBox workspace separately with its own API key. The application does not use the global InstaBox CLI login. Workspace inventory is isolated; no sample machines are inserted into the live fleet.

## Live lifecycle actions

Live lifecycle controls are enabled automatically on every application launch and after restore. The top bar displays **LIVE WRITES ENABLED**. There is no separate enable switch. Manual pause/resume actions still show a confirmation dialog and require a freshly verified provider state. The application tracks the provider operation and verifies final state; if a request outcome is uncertain, it reconciles read-only instead of blindly resending a non-idempotent command. Startup never replays an interrupted or pending operation.

## Runtime and cooldown

Cooldown and runtime values are based on provider data. When a value is unavailable, the UI should show it as unknown rather than estimate it. The scheduler must not be used to cycle lifecycle actions to bypass runtime or cooldown policy.

## Automation

Use the global automation pause to suspend scheduled tasks. Preview a schedule before saving it. A schedule will be revalidated at execution time. After an app restart, saved schedules remain active and may run only at their configured due time after the usual workspace, machine-state, cooldown and pending-operation checks. Missed runs are skipped and recorded rather than replayed in a burst. Use the global automation pause to stop scheduled tasks.

## SSH aliases and diagnostics

Aliases are local names in the user's OpenSSH config. SSH diagnostics check local configuration and gateway reachability but do not attempt to log in. The actual SSH command uses the account-specific provider-issued certificate and gateway configuration. A certificate is short-lived and is regenerated after restore.

## Groups, tags and saved views

Groups, tags and favorites are local organization metadata. They do not rename or mutate provider machines. Saved views can filter by workspace, group, state, tag, favorites, cooldown, stale state, pending operations and SSH readiness.

## Encrypted migration backup

Use Settings → Full migration backup. Choose a strong passphrase and store it separately from the backup file. The backup contains API credentials and SSH user keys encrypted; short-lived SSH certificates are not migrated. Test restore before reinstalling Windows.

## Diagnostics and signed updates

Diagnostics exports are redacted, but inspect the file before sharing. Signed update checks require an HTTPS manifest hosted by the product owner and signed by the matching release private key. Downloaded EXEs can be verified against the manifest's SHA-256. Updates are manual in v1.0.0.
