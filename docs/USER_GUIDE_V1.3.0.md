# User Guide — InstaBox Control Center v1.3.0

## VPS Metrics monitor

Open **VPS metrics** from the sidebar. The monitor uses the currently selected real VPS; if none is selected, choose a VPS from VPS management first.

- Choose **1h** or **24h** to select the provider history window.
- CPU is plotted from provider `cpuUsedPct` samples; this is CPU time over the VPS allocated vCPUs (0–100%).
- Memory is plotted from provider `memUsed` against `memTotal`; both are byte values and are displayed as guest memory touched against total memory.
- Network and Disk I/O panels plot explicit per-sample values only when those fields are returned by the provider.
- The provider's `diskTotal` field is capacity, not read/write activity. It is never treated as Disk I/O.
- A monthly/hourly egress aggregate is not converted into invented sample points. If the provider does not return a per-sample Network or Disk I/O series, the chart displays **No data in this range.**
- Host samples are returned at approximately 30-second intervals, oldest first. The chart uses provider timestamps when available.
- Network excludes SSH and public-port gateway traffic; this is not a complete view of all billable network traffic.

The provider SDK currently documents per-sample CPU and memory fields plus `diskTotal` capacity; it does not document a per-sample `diskUsed`, network, or disk read/write series. Its usage API exposes `egressBytes` as an hourly aggregate. Consequently, with the currently documented API response, CPU and Memory can show spline data while Network and Disk I/O may honestly remain in the no-data state until InstaBox exposes per-sample values.

### When metrics polling runs

Metrics are read-only. The app fetches immediately when the VPS Metrics page is active, then refreshes every 30 seconds while the page is active and the application is the visible foreground window. Polling stops when you navigate to another page, switch to another application, minimize the window or hide the application to the system tray. Returning to the monitor starts a fresh read. The metrics request never starts or resumes a paused VPS. The app suspends sampling while the selected VPS is not in the `RUNNING` state and resumes with a fresh read after provider state returns to `RUNNING`.

A failed refresh is shown in the monitor. The last successful sample remains available when it belongs to the same VPS and time range.

## SSH certificate lifetime

New and refreshed SSH certificates are requested with a 24-hour lifetime (`ttlSeconds: 86400`). The provider's returned `expiresAt` is the source of truth and is shown by the application; if the provider returns a shorter lifetime, the app reports that actual expiry rather than claiming it is one day.

The SSH connection center classifies certificates as **EXPIRING SOON** only during the final two hours. This avoids flagging a newly issued 24-hour certificate immediately. The warning/notification is not a background renewal loop.

The 24-hour request is used for:
- Initial SSH alias generation.
- Manual certificate refresh.
- Refresh after a provider-verified resume.
- The user-armed one-shot SSH reconnect after provider cooldown expiry.

## Test SSH handshake

Choose **Test SSH handshake** to make one non-interactive connection attempt using the configured OpenSSH alias. The test respects the current host-key policy, disables password prompts, uses one connection attempt and a bounded timeout, allocates no PTY and sends no remote command. It does not change VPS lifecycle state.

## Existing operating safeguards

- Live lifecycle controls are enabled on interactive GUI startup; this does not submit a lifecycle operation.
- Manual pause/resume remains confirmation-gated and requires fresh provider state.
- Interrupted or ambiguous lifecycle operations are reconciled read-only and are never blindly replayed.
- Cooldown timestamps are provider-authoritative. Auto-connect after cooldown remains user-armed and one-shot; it does not resume a VPS.
- Use **Settings → Full migration backup** before reinstalling Windows or moving to another PC. SSH certificates are regenerated after restore; local key pairs are retained in the encrypted backup.

## Acceptance boundary

Automated tests and Windows x64 cross-compilation do not replace real Windows visual/DPI testing, live provider metrics/SSH acceptance, clean-profile restore or the 72-hour soak. See `RELEASE_ACCEPTANCE_v1.3.0.md`.
