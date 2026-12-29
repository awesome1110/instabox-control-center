# v1.1.0 Release Acceptance Checklist

## Automated build and regression
- [ ] `go test ./...` passes.
- [ ] `go vet -unsafeptr=false ./...` passes.
- [ ] Windows x64 GUI build succeeds with CGO disabled.
- [ ] Windows core test binary cross-compiles.
- [ ] Executable has a valid PE header and AMD64 machine type.
- [ ] SHA-256 sidecar matches the versioned executable.
- [ ] Dependency and secret scan shows no new third-party dependency or committed signing private key.

## Dashboard
- [ ] Machine, running, paused and tracked-runtime KPI values match underlying provider-backed state.
- [ ] Uncertain machine states are excluded from verified running/paused counts.
- [ ] Stale, cooldown, pending-operation and SSH setup indicators match Fleet health.
- [ ] KPI cards navigate to the intended destination and preserve the intended filter.
- [ ] Sync all requests synchronization only for enabled, non-demo workspaces.
- [ ] Workspace status correctly distinguishes disabled, rate-limited, never-synced, degraded and aging data.
- [ ] Attention rows open the correct VPS details.
- [ ] Empty-account dashboard contains no synthetic machines and provides a connect-account path.
- [ ] Overview scrolls correctly and off-screen cards cannot receive focus/clicks.

## VPS inventory
- [ ] All VPS resets quick filter and shows provider-backed inventory only.
- [ ] Favorites, Cooldown, Stale, Pending and SSH ready filters match the equivalent saved-view results.
- [ ] Quick filters compose with search and RUNNING/PAUSED/STOPPED filters.
- [ ] Saved view apply/clear transitions do not leave stale quick-filter state.
- [ ] Quick filters are usable with Tab/Shift+Tab and Enter.
- [ ] Narrow widths reflow filters without clipping.
- [ ] Bulk pause/resume remains confirmation-gated and account scoped.

## Existing regression gates
- [ ] Multi-workspace account isolation and real provider inventory.
- [ ] Manual pause/resume and operation reconciliation without blind replay.
- [ ] Provider-returned cooldown handling and one-shot SSH reconnect.
- [ ] SSH alias/certificate refresh and actual OpenSSH connection.
- [ ] Global automation pause, schedule previews, timezone/DST and missed-run behavior.
- [ ] Encrypted backup export, wrong-passphrase rejection and clean-profile restore.
- [ ] Windows startup, tray, notifications, themes, high contrast and DPI scaling.
- [ ] Signed update manifest and artifact verification.
- [ ] 72-hour soak with CPU/RAM/API/recovery measurements.

Do not call the release production-certified until all applicable Windows and live-provider checks are recorded.
