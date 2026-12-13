# Implementation status — v0.9.2

| Area | Status | Notes |
|---|---|---|
| Multi-account API identity and isolation | Implemented | Credential Manager and workspace identity checks. |
| Inventory and pagination | Implemented | Provider inventory only; no synthetic VPS records. |
| Monitoring and adaptive backoff | Implemented in source | Per-account workers, 429 rate-limit state, `Retry-After`, bounded backoff and stale state; live provider acceptance pending. |
| Provider resource metrics | Implemented in source | Read-only metrics endpoint; live response-shape acceptance pending. |
| Workspace usage | Implemented in source | Per-workspace usage summary; live acceptance pending. |
| Runtime tracking | Implemented | Observation-bounded intervals and uncertain gaps. |
| Provider cooldown manager | Implemented in source | Provider-reported cooldown, countdown, notifications, resume guard and one-shot SSH reconnect; live response-shape acceptance pending. |
| Pause/resume | Implemented in source | Persistent queue, idempotency, durable submission boundary and final-state verification. |
| Restart operation recovery | Implemented in source | Automatically reconciles interrupted operations read-only; legacy ambiguous submissions are never replayed. Startup recovery mock regression test added. |
| Ambiguous operation resolution | Implemented in source | Check status and explicit NOT_APPLIED resolution only after fresh provider state verification. |
| Per-workspace rate-limit handling | Implemented in source | HTTP 429, structured retry metadata and `Retry-After`; blocks only affected workspace. |
| Account management | Implemented | Add, rename, replace key, enable/disable, sync and remove. |
| SSH aliases and certificates | Implemented in source | Direct account-scoped API, per-workspace Ed25519 keys, short-lived cert and host CA trust; live acceptance pending. |
| One-shot cooldown auto-connect | Implemented in source | User-armed, one-shot SSH attempt; no Resume API, retry loop or automatic re-arm. |
| Scheduling | Implemented in source | One-time/daily/weekly, IANA time zones and DST handling. |
| Tray and notifications | Implemented / partial | Windows-side behavior needs physical acceptance testing. |
| Windows startup | Implemented in v0.9.1 | HKCU Run key, optional start minimized, no admin rights; never enables live writes. |
| Full migration backup | Implemented in source | AES-256-GCM encrypted; temporary and promoted-file verification; restore preview; encrypted and SQLite safety copies before import. Physical clean-profile restore pending. |
| Windows service / Named Pipe IPC | Not implemented | Requires separate threat model and IPC design. |
| 72-hour soak and performance targets | Not verified | Requires physical Windows test workload. |

## v0.9.2 acceptance status

- Unit tests: passed (`go test ./...`).
- Race tests: passed for core and SSH packages; selected encrypted-backup tests also passed under race detector.
- Static analysis: passed (`go vet ./...`).
- Windows x64 cross-compilation: passed (`GOOS=windows GOARCH=amd64 CGO_ENABLED=0`).
- Windows test-binary cross-compilation: passed for core, portable backup and startup packages.
- Live InstaBox account tests and physical Windows 11 UI/startup/restore tests: not performed in this environment.
