# Product Requirements — v1.3.0 Metrics Monitor and 24-hour SSH certificates

This addendum extends the v1.2.0 baseline. It does not replace existing lifecycle, workspace isolation, scheduling, backup, recovery or SSH safety requirements.

## 1. VPS Metrics monitor

### User experience
- Provide a dedicated **VPS metrics** monitor for the currently selected real, provider-backed machine.
- Offer **1h** and **24h** time ranges, matching the provider metrics window.
- Render four spline-chart panels: **CPU**, **Memory**, **Network**, and **Disk I/O**.
- Show provider samples in chronological order, latest sample and last successful update time.
- Use the provider's actual timestamp and values. Do not fabricate missing samples, interpolate missing series into existence, or convert disk capacity into disk I/O.
- Show `No data in this range.` when the provider does not return samples for a chart.
- Keep Network and Disk I/O panels ready to render their per-sample series if the provider returns those fields. A single aggregate egress total must not be presented as a time-series.
- Include the provider caveat that host network metrics exclude SSH and public-port gateway traffic.

### Polling and resource use
- Fetch immediately when the VPS Metrics page becomes active and the application is the visible foreground window.
- Refresh at most once every 30 seconds while the monitor remains the visible foreground window.
- Do not poll when another page is active, the application loses foreground focus, is minimized, or is hidden to the system tray. Cancel an in-flight metrics GET when the monitor becomes inactive or the app leaves the foreground.
- Resume with a fresh read when the user returns to the monitor.
- Never start, resume, wake or otherwise change VPS lifecycle state to obtain metrics. Metrics requests are read-only. Only poll a VPS whose provider state is `RUNNING`; paused/stopped/transitioning VPS instances are not queried.
- Keep at most one metrics request in flight. If the selected VPS or time range changes during a request, fetch the new selection after the current request completes.
- Preserve the last successful data for the same VPS/range if a later refresh fails; clearly show the refresh error and timestamp rather than silently presenting the error as current data.

### Data mapping
- CPU uses provider `cpuUsedPct` values (0–100).
- Memory uses provider `memUsed` and `memTotal` byte values; the chart displays used memory against total memory.
- `diskTotal` is disk capacity, not disk I/O. It must not be used as a read/write series.
- Network egress totals returned by usage/billing APIs are hourly aggregates, not per-sample points; do not fabricate a spline from a single total.
- The currently documented SDK sample schema includes timestamp, `cpuUsedPct`, `cpuCount`, `memUsed`, `memTotal` and `diskTotal`; `diskUsed` is not reported yet. Until the provider exposes additional per-sample fields, Network and Disk I/O panels must remain no-data states.
- Network and Disk I/O charts may plot only explicit provider per-sample values. Unknown or absent fields remain no-data states.

## 2. SSH certificate lifetime

- Every new or refreshed provider SSH certificate request must include `ttlSeconds: 86400` (24 hours).
- The same setting must apply to initial alias generation, manual refresh, post-resume refresh and the one-shot cooldown reconnect flow because these flows share the same provider certificate request.
- The provider-returned `expiresAt` remains authoritative and must be stored/displayed; never assume the provider granted a full day if the response says otherwise.
- Use a two-hour warning window for the `EXPIRING SOON` state, Fleet Health count, Overview attention and expiry notification. A newly issued 24-hour certificate must not be reported as expiring immediately.
- Keep notification de-duplication and explicit refresh behavior. Do not add a recurring certificate refresh loop.

## 3. UI and accessibility

- Match the provider-style two-column chart layout at normal desktop widths; reflow to one column on narrow windows.
- Use smooth spline paths, clear axes/units, readable legends and distinct series labels.
- Keep 1h/24h and Refresh now controls keyboard-accessible.
- Preserve dark/light themes, high contrast, DPI scaling, focus outlines and the shared spacing/icon/text alignment system.
- Chart content must remain scrollable at compact window heights.

## 4. Preserved invariants

- Provider-backed inventory only; no demo machines in live monitoring.
- Workspace API-key isolation.
- Live writes enabled on interactive GUI startup, without submitting a write at startup.
- Manual pause/resume confirmation and fresh provider-state checks.
- Read-only recovery of interrupted operations; never blindly replay a non-idempotent lifecycle POST.
- Provider-authoritative runtime and cooldown timestamps.
- No cooldown bypass or automated pause/resume loop.
- Encrypted migration backup, Windows Credential Manager and SSH key protections remain intact.

## 5. Release exit criteria

- Automated tests cover provider sample parsing, CPU/memory byte units, optional network/disk fields, timestamp ordering and no-data behavior.
- API tests verify `ttlSeconds` is exactly 86400 on every SSH certificate request.
- Go tests, static analysis, race checks where available and Windows x64 compilation pass.
- PE architecture and SHA-256 package checks pass.
- Actual Windows visual testing and live provider tests remain mandatory external gates; cross-compilation is not visual or live-API acceptance.
