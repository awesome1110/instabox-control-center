# v1.6.0 Release Acceptance Checklist

## Automated
- [x] CPU trend statistics and direction tests
- [x] Timestamp requirement and insufficient sample tests
- [x] Falling trend does not create threshold forecast
- [x] Forecast horizon bounded to 24 hours
- [x] Memory percentage requires valid used/total bytes
- [x] Metrics CSV export contains approved fields only
- [ ] Full repository race suite (not required for build, report separately if incomplete)
- [ ] Windows live GUI acceptance

## Windows 11 manual
- [ ] Open VPS Metrics for a RUNNING provider-backed VPS and confirm insights appear after enough timestamped samples.
- [ ] Confirm no forecast appears with fewer than four valid samples or less than 90 seconds of span.
- [ ] Confirm falling/stable trends do not show a threshold arrival estimate.
- [ ] Confirm memory analysis remains unavailable if provider total bytes are missing or invalid.
- [ ] Export samples and inspect CSV headers, UTC timestamps and blank missing fields.
- [ ] Confirm leaving the Metrics page or losing foreground focus cancels polling.
- [ ] Confirm minimize and tray hide stop polling.
- [ ] Confirm paused/stopped VPS are not woken.
- [ ] Test layout and keyboard navigation at 100%, 125%, 150% and 200% DPI.
- [ ] Restore an encrypted v1.5.0 backup and verify accounts, schedules, SSH settings and alert thresholds.
- [ ] Complete a 72-hour stability soak.
