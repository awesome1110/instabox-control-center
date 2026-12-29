# UI Style Audit — v1.3.0

## VPS Metrics monitor

- Added a four-panel CPU, Memory, Network and Disk I/O layout matching the provider's two-column metrics view.
- Added cubic-Bezier spline paths with sample markers, horizontal grid lines, readable axis labels and multi-series legends.
- Added 1h/24h controls, Refresh now and VPS navigation.
- Added responsive one-column layout below the desktop width threshold and retained normal page scrolling.
- Kept the provider's actual data units: CPU percentage, memory bytes/GiB and explicit byte series for Network/Disk I/O.
- Empty provider series render `No data in this range.`; the UI does not draw placeholder curves or infer disk I/O from disk capacity.
- Added a visible live/paused status with last-update and next-refresh information.

## Monitoring behavior

- Automatic metrics reads run only while VPS Metrics is the active foreground page and the selected VPS state is RUNNING.
- Navigating away, switching to another application, minimizing or hiding to tray cancels an in-flight metrics read and pauses future requests.
- Returning to the page triggers a fresh provider read.
- Metrics requests are read-only, never wake paused/stopped VPS instances, and are skipped while the selected VPS is not RUNNING.

## SSH certificate UX

- New and refreshed provider certificates request a 24-hour lifetime.
- Expiry warning state changed from 24 hours to the final two hours, preventing immediate warning on a newly issued 24-hour certificate.
- SSH connection-center filter and summary card now distinguish certificates with more than two hours remaining.

## Visual acceptance still required

Run on Windows 11 at 100%, 125%, 150% and 200% scaling. Inspect Overview, VPS Metrics, SSH connection center, alias editor and diagnostics at full and narrow window widths. Verify chart axes/legends, no-data states, one-column reflow, scrolling, keyboard focus, high contrast, theme switching and multi-monitor DPI transitions. Cross-compilation is not visual QA.
