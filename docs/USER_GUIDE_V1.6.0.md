# InstaBox Control Center v1.6.0 — User Guide

## Resource trend insights

Open **VPS Metrics** and select a real provider-backed VPS that is RUNNING. The application continues to fetch metrics only while the Metrics page is visible and the application is the foreground window. It refreshes no more often than every 30 seconds.

The new Resource trend insights panel summarizes provider-returned CPU and memory samples:
- **Now** is the latest valid sample.
- **Avg** is the arithmetic mean of valid samples in the selected 1h/24h range.
- **Peak** is the highest valid sample in that range.
- **RISING / FALLING / STABLE** is calculated only when at least four timestamped samples span 90 seconds or more.
- The optional threshold estimate is a straight-line calculation from the recent sample trend. It is informational only and never triggers an action.

Memory utilization requires both provider-reported used and total bytes. Invalid or incomplete values are omitted rather than guessed.

## Export provider samples

Use **Export samples CSV** to write the currently loaded sample window to the application's data directory. The CSV contains timestamps and provider-returned metric fields, plus a derived memory percentage when valid. It does not contain credentials, private keys, certificates, credential paths or raw provider responses.

## Monitoring behavior

- Leaving VPS Metrics, switching to another application, minimizing or hiding to tray cancels an in-flight request and pauses future sampling.
- Returning to the visible foreground Metrics page starts a fresh read for the selected RUNNING VPS.
- Paused or stopped VPS instances are not woken for metrics collection.
- Trend insights use only the samples already loaded in memory; they do not create a second poller or background history.
- Forecasts are not guarantees and do not automatically pause, resume, restart or schedule a VPS.

## Preserved behavior

All v1.5.0 accounts, VPS settings, automation schedules/history, SSH configuration, 24-hour certificate requests, resource alert thresholds, encrypted migration backups, themes and startup settings remain supported.
