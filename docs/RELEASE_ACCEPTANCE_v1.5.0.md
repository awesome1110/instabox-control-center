# v1.5.0 Release Acceptance Checklist

## Fleet Intelligence
- [ ] Readiness score reasons match provider-backed state and are explainable.
- [x] Demo records are excluded.
- [ ] Stale/uncertain, failed, pending, recent failed, rate-limited and certificate conditions create correct findings.
- [ ] Workspace summaries match provider-backed inventory and tracked session totals.
- [x] 7-day and 30-day comparisons use current vs preceding equal-length periods.
- [x] Runtime confidence is shown per VPS; runtime is not represented as provider billing.
- [x] CSV excludes credentials, private keys, certificates, credential paths and raw provider payloads.

## Resource alerts
- [x] Defaults migrate to CPU 85% and memory 90%.
- [x] Threshold controls persist in State and encrypted migration backup.
- [x] Alert requires two consecutive provider samples over threshold.
- [x] Missing memory total does not trigger or infer a percentage.
- [ ] Alerts are evaluated only on visible foreground VPS Metrics page for RUNNING VPS.
- [ ] No polling or alert evaluation occurs in background, on another page, while minimized/tray-hidden or for paused/stopped VPS.
- [ ] Existing 30-second polling cancellation and no-wake behavior remain intact.
- [ ] Alert episode deduplication resets after the metric falls below threshold.
- [x] Notifications respect app notification settings and quiet hours.

## Automated regression
- [x] Selected race tests for core, SSH diagnostics/config, metric parsing and intelligence.
- [ ] Full repository race suite (exceeded execution window; not claimed).
- [x] `go test ./...`
- [x] `go vet -unsafeptr=false ./...`
- [x] Windows x64 GUI build and Windows core test-binary cross-compilation
- [x] Windows x64 vet, PE AMD64 and SHA-256 verification

## External acceptance
- [ ] Windows 11 visual/keyboard/DPI testing at 100%, 125%, 150% and 200%.
- [ ] Live provider resource alert test with two consecutive CPU/memory samples.
- [ ] Confirm no background metrics reads when leaving the monitor or app focus.
- [ ] Clean-profile encrypted backup restore preserving intelligence settings and v1.4.0 schedules/history.
- [ ] Multi-workspace isolation and CSV privacy review.
- [ ] 72-hour stability soak.

Do not call the release production-certified until external acceptance is recorded.
