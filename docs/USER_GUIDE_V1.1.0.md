# User Guide — InstaBox Control Center v1.1.0

## Overview

Overview is now the command center for your connected InstaBox workspaces.

- **Machines** opens the complete provider-backed VPS inventory.
- **Running** and **Paused** open those state filters. Counts exclude machines whose provider state is uncertain.
- **Runtime today** opens runtime reports. This is application-tracked runtime, not provider billing.
- **Stale inventory**, **Cooldowns**, **Machines with ops** and **SSH setup needed** open the relevant diagnostic or management pages.
- **Quick actions** provide shortcuts to common pages and Sync all. Sync all queues a refresh for enabled workspaces; it does not imply that the refresh has completed.
- **Needs attention** lists VPS instances with stale state, active cooldowns, missing SSH setup, expiring SSH certificates or operations requiring review. Select Details to open that VPS.
- **Workspace sync** shows last successful sync age and current status. Use Sync to request a refresh for one workspace.
- **Recent operations** provides a short view of the latest lifecycle activity.

## VPS inventory quick filters

Open **VPS management**. Search and lifecycle-state filters remain available. The quick-filter row adds:

- **All VPS** — clears the operational quick filter and lifecycle-state filter while keeping the search query.
- **Favorites** — shows machines marked as favorites.
- **Cooldown** — shows machines with an active provider cooldown.
- **Stale** — shows machines whose state is uncertain or marked stale.
- **Pending** — shows machines with an active/pending lifecycle operation.
- **SSH ready** — shows machines with the required alias, host and certificate path configured.

Quick filters combine with the search query and selected lifecycle-state filter. They do not change VPS configuration. Saved views continue to work as before.

## Important operating rules

- Live lifecycle authorization is enabled for the interactive GUI session. Startup does not itself submit pause/resume requests.
- Manual pause/resume actions remain confirmation-gated.
- Interrupted or ambiguous operations are reconciled read-only and are never blindly replayed.
- Cooldown timestamps and runtime limits come from InstaBox responses. Missing provider data remains unknown; the application does not invent a fixed cooldown.
- Auto-connect after cooldown is a user-armed, one-shot SSH connection. It does not resume a VPS or run a reconnect loop.
- Back up the application with **Settings → Full migration backup** before reinstalling Windows or moving to another PC.

## Known acceptance boundary

The v1.1.0 source release includes automated tests, static analysis and a Windows x64 build. The user must still complete Windows 11 visual/DPI acceptance, live provider and SSH checks, encrypted restore verification and the 72-hour soak. See `RELEASE_ACCEPTANCE_v1.1.0.md`.
