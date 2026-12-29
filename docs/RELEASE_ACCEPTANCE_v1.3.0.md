# v1.3.0 Release Acceptance Checklist

## Automated build and regression
- [ ] `go test ./...` passes.
- [ ] `go vet -unsafeptr=false ./...` passes.
- [ ] Race tests for metrics parsing, SSH diagnostics/config and core state pass where supported.
- [ ] Windows x64 GUI build succeeds with CGO disabled.
- [ ] Windows x64 core test binary cross-compiles.
- [ ] Executable has a valid PE header and AMD64 machine type.
- [ ] SHA-256 sidecar matches the versioned executable.
- [ ] No new third-party Go dependency or committed signing private key.

## VPS Metrics monitor
- [ ] Opening VPS Metrics for a real selected VPS starts one read-only provider metrics request.
- [ ] The page shows 1h and 24h controls; query windows match the selected range.
- [ ] CPU chart maps `cpuUsedPct` to a 0–100% axis.
- [ ] Memory chart maps `memUsed`/`memTotal` bytes to the correct usage and capacity axis.
- [ ] Provider timestamps are ordered oldest to newest and plotted against the selected window.
- [ ] Network and Disk I/O plot only explicit per-sample fields returned by the provider.
- [ ] `diskTotal` is never interpreted as disk I/O.
- [ ] Aggregate egress totals are never turned into a fabricated time-series.
- [ ] Missing network/disk data shows `No data in this range.` with no synthetic points.
- [ ] At most one metrics request is in flight; automatic refresh occurs no more frequently than every 30 seconds.
- [ ] Polling stops after navigating away from VPS Metrics.
- [ ] Polling stops while the app is not in the foreground, minimized or hidden to the system tray.
- [ ] An in-flight metrics GET is canceled when the app loses foreground activation, is minimized or is hidden.
- [ ] Returning to the visible monitor triggers a fresh read.
- [ ] Metrics requests do not call start/resume/pause or otherwise wake paused VPS instances.
- [ ] No metrics API requests are made while the selected VPS is paused, stopped or in a lifecycle transition; sampling resumes after provider state is RUNNING.
- [ ] A transient refresh failure is visible; last successful same-machine/same-range data is not mislabeled as fresh.
- [ ] Chart panels reflow to one column on narrow windows and remain scrollable.

## SSH certificate lifetime
- [ ] API request body includes `ttlSeconds: 86400` for initial SSH connection creation.
- [ ] Manual refresh, post-resume refresh and one-shot cooldown reconnect use the same 24-hour request path.
- [ ] The provider-returned `expiresAt` is stored and displayed as authoritative.
- [ ] A fresh 24-hour certificate is not immediately classified as expiring.
- [ ] SSH readiness, Fleet Health, Overview attention and expiry notifications use the two-hour warning window.
- [ ] A certificate inside the final two hours is classified as expiring; an expired certificate remains a separate failure.
- [ ] No recurring or automatic refresh loop is introduced.

## Existing SSH safety
- [ ] Private-key file contents are never read or displayed by diagnostics.
- [ ] Handshake test uses the selected alias/config, BatchMode, bounded timeout, one connection attempt, no PTY, disabled multiplexing and no remote command.
- [ ] Handshake test respects user host-key policy; unknown/changed host keys are not auto-accepted.
- [ ] Certificate refresh remains an explicit/user-authorized action or part of the existing verified-resume/armed-one-shot flow.
- [ ] Terminal launch opens one SSH terminal only.

## Existing regression gates
- [ ] Multi-workspace account isolation and provider-only inventory.
- [ ] Pause/resume confirmation and read-only operation reconciliation.
- [ ] Provider-returned cooldown handling and one-shot SSH reconnect.
- [ ] Existing alias generation, host CA trust and unmanaged SSH config preservation.
- [ ] Global automation pause, schedule previews, timezone/DST and missed-run behavior.
- [ ] Encrypted backup export, wrong-passphrase rejection and clean-profile restore.
- [ ] Windows startup, tray, notifications, themes, high contrast and DPI scaling.
- [ ] Signed update manifest and artifact verification.
- [ ] 72-hour soak with CPU/RAM/API/recovery measurements.

## External acceptance still required
- [ ] Windows 11 visual/DPI/keyboard testing at 100%, 125%, 150% and 200%.
- [ ] Live provider metrics request on running and paused test VPS; verify no lifecycle change.
- [ ] Confirm which Network/Disk I/O fields the live provider actually returns; missing fields must remain no-data.
- [ ] Live SSH certificate issuance and refresh; verify the provider-returned expiry is approximately 24 hours.
- [ ] Real SSH handshake and host-key failure scenarios.
- [ ] Clean-profile encrypted backup restore.
- [ ] 72-hour resource and reliability soak.

Do not call the release production-certified until the Windows and live-provider checks are recorded.
