# Implementation status — v0.8.0

| Area | Status | Notes |
|---|---|---|
| Multi-account API identity and isolation | Implemented | Credential Manager and workspace identity checks. |
| Inventory and pagination | Implemented | Provider inventory only; no synthetic VPS records. |
| Monitoring and adaptive backoff | Implemented | Per-account workers, rate-limit handling and stale state. |
| Provider resource metrics | Implemented in source | Read-only `GET /v1/machines/{id}/metrics`; flexible response decoding; requires live acceptance against an account. |
| Workspace usage | Implemented in source | `GET /v1/usage` per workspace key; machine, snapshot and storage quota summary; live acceptance pending. |
| Runtime tracking | Implemented | Observation-bounded intervals and uncertain gaps. |
| Provider cooldown manager | Implemented in source | Provider `cooldownUntil` and `machine_cooldown` retry-after; countdown, notifications, resume guard and one-shot SSH reconnect after cooldown. Live response shape still needs acceptance. |
| Pause/resume | Implemented in source | Persistent operation queue, idempotency and provider verification. |
| Account management | Implemented | Add, rename, replace key, enable/disable, sync and remove. |
| SSH aliases | Direct API implementation | Per-workspace Ed25519 key pair; direct connections endpoint; short-lived cert; host CA trust. No InstaBox CLI dependency. |
| Cooldown auto-connect | Implemented in source | User-armed one-shot SSH terminal attempt after provider cooldown; refreshes certificate; no Resume API call, keepalive, retry loop or automatic re-arm. |
| Automatic SSH certificate renewal | Implemented in source | After verified resumes and external PAUSED → RUNNING transitions. |
| One-time scheduling | Implemented | Persistent; missed runs skipped. |
| Daily/weekly scheduling | Implemented in source | IANA time zone, DST policy, next-run persistence and missed-run skip. |
| Tray and notifications | Implemented / partial | Tray and balloon notifications; preferences persistence remains partial. |
| Windows service / Named Pipe IPC | Not implemented | Future milestone. |
| First-run database backup | Implemented in source | One-time SQLite online backup before first v0.8.0 state write; physical Windows verification pending. |
| 72-hour soak and performance targets | Not verified | Requires physical Windows test workload. |
