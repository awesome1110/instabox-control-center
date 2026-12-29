# Product Requirements — v1.6.0 Advanced Monitoring & Predictive Operations

This addendum extends v1.5.0 and preserves every earlier requirement and operational safeguard.

## 1. Provider-sample trend insights
- Add descriptive CPU and memory statistics to the existing VPS Metrics page: current, average, peak, minimum, sample count and direction of trend.
- CPU utilization must use provider-reported percentages in the inclusive 0–100 range.
- Memory utilization may be derived only when both provider-reported used and total bytes are present, total is positive, and used is between zero and total.
- Time-based trends require at least four valid, timestamped samples spanning at least 90 seconds. Missing timestamps, insufficient samples or unusable time ranges must show an explicit unavailable state.
- Trend slope uses recent provider samples (at most the latest 20 observations) and is displayed in percentage points per minute.
- Threshold arrival estimates are optional, clearly labelled straight-line estimates, shown only for rising CPU/memory trends below the configured threshold and only when the estimated arrival is within 24 hours.
- Forecasts are informational only. They must never trigger lifecycle actions, modify schedules, alter alert thresholds, or submit provider writes.
- Estimates must not be described as guarantees, predictions of provider capacity, or SLA warnings.

## 2. Metrics CSV export
- Add an action on the visible VPS Metrics page to export the currently loaded provider sample window.
- Export timestamp (UTC), CPU percentage, memory used/total bytes and derived memory percentage when valid, plus provider-returned network and disk I/O fields when present.
- Missing values remain blank. Do not fabricate network/disk values, sample timestamps, or memory totals.
- Do not include API credentials, private keys, certificates, credential paths, raw provider JSON or account secrets.
- Write to the existing application data directory and report the final path or the write error to the user.

## 3. Monitoring boundaries
- Trend analysis is local computation over the in-memory samples already fetched by the existing monitor.
- Do not add polling, background sampling, persistence of raw telemetry, or additional provider API requests.
- Preserve the existing foreground-only rule: metrics requests occur only while VPS Metrics is the visible foreground page for a real provider-backed RUNNING VPS, no more often than every 30 seconds.
- Preserve cancellation on page changes, focus loss, minimize and tray hide. Paused/stopped machines are never woken for metrics.
- Resource alert evaluation remains two-consecutive-sample and foreground-only as implemented in v1.5.0.

## 4. UI
- Add a compact Resource trend insights panel above the existing spline charts.
- Use consistent typography, spacing and alignment with existing native Win32 controls.
- Reflow to a single column below the existing 760 logical-pixel breakpoint.
- Keep the existing 1h/24h controls and four spline-chart panels intact.
- Show sample count, timestamp span and latest-sample age where provider timestamps exist.

## 5. Compatibility and release gates
- No state schema migration is required; trend analysis is transient and CSV export is user-initiated.
- Preserve all v1.5.0 settings, thresholds, accounts, VPS inventory, schedules/history, SSH configuration, certificate lifetime, backups, themes, startup settings and signed-update verification.
- Unit tests cover trend thresholds, timestamp requirements, insufficient samples, falling/stable trends, memory validity, forecast horizon and CSV privacy.
- `go test ./...` and `go vet -unsafeptr=false ./...` must pass.
- Windows x64 GUI build, Windows x64 core test-binary cross-compilation, PE AMD64 verification and SHA-256 sidecar verification are required.
- Windows visual/DPI/keyboard testing, live provider metric behavior, encrypted backup restore and 72-hour stability remain external acceptance gates.
