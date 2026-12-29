# InstaBox Control Center — Product Requirements Addendum v1.1.0

**Baseline:** v1.0.2 source package  
**Release scope:** Dashboard, VPS inventory workflow and release hardening  
**Target:** Windows 11 x64, Go 1.23+, native Win32/GDI, CGO disabled

This addendum extends `PRODUCT_REQUIREMENTS_v1.0.2.md`. All existing P0/P1 requirements and security invariants remain in force unless explicitly amended here. This is an implementation addendum, not a claim that external Windows or provider acceptance has passed.

## 1. v1.1.0 goals

1. Make Overview a practical command center rather than a static summary.
2. Reduce the number of steps needed to locate VPS instances needing attention.
3. Make workspace synchronization freshness and state visible without implying that local data is live when it is stale.
4. Preserve all existing account, lifecycle, runtime, cooldown, SSH, automation, backup and update behavior.
5. Keep every dashboard action keyboard accessible and DPI aware.

## 2. Dashboard requirements

### REQ-DASH-001 — Provider-backed fleet KPIs (P1)
- Show total provider-backed machines, verified running machines, verified paused machines and application-tracked runtime for today.
- Running/paused counts must exclude uncertain machine state.
- Runtime must be labelled as application-tracked runtime, not provider billing or plan usage.
- Each KPI must navigate to a relevant detail page or filtered inventory view.
- Empty workspaces must remain empty; the dashboard must not synthesize sample machine data.

### REQ-DASH-002 — Readiness and attention indicators (P1)
- Show stale inventory, active provider cooldowns, machines with pending lifecycle operations and machines missing SSH setup.
- Surface machines with uncertain/stale state, provider cooldowns, SSH certificate expiry and operations requiring review.
- Prioritize items needing immediate review and provide direct navigation to VPS details or the relevant management page.
- Stale/unknown data must never be presented as healthy or provider-confirmed.

### REQ-DASH-003 — Workspace sync status (P1)
- Show each connected workspace's last successful sync age and a human-readable status.
- Distinguish disabled, rate-limited, never-synced, degraded and aging synchronization states.
- Provide a per-workspace Sync action and a Sync all action for enabled, non-demo workspaces.
- A sync action reports that synchronization was requested; it must not claim completion until the provider result is received.

### REQ-DASH-004 — Quick navigation (P1)
- Provide shortcuts to VPS management, Fleet health, Runtime & cooldown, SSH aliases and Accounts.
- All shortcuts must perform real navigation and remain keyboard accessible.
- Avoid decorative or inert controls.

### REQ-DASH-005 — Dashboard scrolling (P1)
- Overview content must participate in the same scroll behavior as other long pages.
- Controls outside the visible viewport must not remain in the keyboard tab order or clickable hit map.

## 3. VPS inventory workflow requirements

### REQ-VPS-005 — Quick operational filters (P1)
- Provide one-click filters for Favorites, Cooldown, Stale, Pending operations and SSH ready, plus All VPS.
- Quick filters must compose with the existing text search and lifecycle state filter.
- Use the same semantics as saved views to avoid divergent filtering behavior.
- Stale filtering must use the shared stale-observation rule: uncertain state, missing observation time, a stale provider-health marker, or an observation older than 45 seconds.
- Applying a saved view or clearing it must reset transient quick-filter state predictably.
- All VPS clears quick and lifecycle-state filters while preserving the search query.
- Quick filtering is read-only and must not modify provider resources or local organization metadata.

### REQ-VPS-006 — Keyboard and responsive behavior (P1)
- Quick filters must remain reachable through Tab/Shift+Tab and Enter.
- Filter controls must reflow on narrower window widths without clipping.
- Existing selection and bulk-action confirmation safeguards must remain unchanged.

## 4. Existing behavior that must remain unchanged

- Independent account-scoped API credentials and machine identity.
- Provider-only VPS inventory and authoritative provider state.
- Live lifecycle authorization enabled for each interactive GUI session, without issuing a write merely on startup.
- Manual pause/resume confirmation and durable operation tracking.
- Read-only reconciliation of interrupted or uncertain operations; never blindly replay lifecycle POST requests.
- Provider-returned cooldown and runtime data only; no guessed cooldown duration or quota.
- One-shot, user-armed SSH reconnect after provider-confirmed cooldown expiry; no resume API call or reconnect loop.
- Existing schedules, global automation pause, notification rules, SSH aliases/certificates, encrypted migration backup/restore, startup settings and signed-update verification.

## 5. Release verification

Automated checks must include `go test ./...`, `go vet -unsafeptr=false ./...`, Windows x64 cross-build, Windows core test-binary cross-compilation, PE architecture verification and SHA-256 sidecar verification.

External acceptance must include Windows 11 visual testing at 100%, 125%, 150% and 200% DPI; collapsed/expanded navigation; keyboard-only operation; multi-account sync; real provider pause/resume and reconciliation; SSH; encrypted backup/restore; and a 72-hour soak. These external checks cannot be inferred from unit tests or cross-compilation.

## 6. Definition of done

The v1.1.0 source milestone is complete when the dashboard and quick-filter behavior are implemented, all automated tests and static analysis pass, the Windows x64 executable is built and verified, and release documentation accurately records all outstanding external acceptance requirements. Production certification remains blocked until those external gates are completed.
