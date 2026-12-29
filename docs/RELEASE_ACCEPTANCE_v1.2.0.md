# v1.2.0 Release Acceptance Checklist

## Automated build and regression
- [ ] `go test ./...` passes.
- [ ] `go vet -unsafeptr=false ./...` passes.
- [ ] Windows x64 GUI build succeeds with CGO disabled.
- [ ] Windows core test binary cross-compiles.
- [ ] Executable has a valid PE header and AMD64 machine type.
- [ ] SHA-256 sidecar matches the versioned executable.
- [ ] No new third-party dependency or committed signing private key.

## SSH connection center
- [ ] Only provider-backed, non-demo VPS machines are listed.
- [ ] Alias search and workspace search work.
- [ ] Configured, Needs setup, Credential issues and Tracked cert filters match local readiness.
- [ ] Pagination reaches every matching VPS and does not lose selection unexpectedly.
- [ ] Missing alias, missing private key, missing certificate, unknown expiry, expired certificate and expiring certificate states are distinct.
- [ ] Private-key file contents are never read or displayed.
- [ ] Handshake test uses the selected alias/config, BatchMode, bounded timeout, one connection attempt, no PTY, disabled connection multiplexing and no remote command.
- [ ] Handshake test respects user host-key policy; unknown/changed host keys are not auto-accepted.
- [ ] Handshake test is one-shot and never issues a pause/resume API call.
- [ ] Successful handshake is reported only after OpenSSH returns success.
- [ ] Failure output is bounded and readable; password prompts are not shown.
- [ ] Certificate refresh is explicit and not repeated automatically.
- [ ] Terminal launch opens one SSH terminal only.

## Dashboard and visual behavior
- [ ] Recent operations action label is not clipped at standard width.
- [ ] Narrow layout uses compact action label.
- [ ] Overview footer scroll hint appears only when content extends below the viewport.
- [ ] SSH setup KPI opens the center with Needs setup filter.
- [ ] Cards, filters, actions and machine rows reflow without clipping.
- [ ] Tab/Shift+Tab and Enter can reach every visible control; off-screen controls cannot receive clicks.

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

Do not call the release production-certified until the Windows and live-provider checks are recorded.
