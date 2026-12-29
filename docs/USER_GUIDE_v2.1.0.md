# User Guide — v2.1.0 Remote Desktop & Automatic Credential Renewal

## Open a full-screen remote desktop

1. Open **Remote desktop** in the sidebar.
2. Select a provider-backed VPS. It must be verified `RUNNING`; the app will not wake or resume a paused VPS.
3. Choose a preset or enter custom dimensions:
   - Width: 800–2560 pixels
   - Height: 600–1600 pixels
4. Select **Open full-screen desktop**.
5. Control Center calls InstaBox's documented desktop-start endpoint, requests an interactive 24-hour stream URL, and opens a local viewer page in Microsoft Edge or Google Chrome app mode when available.
6. Use the viewer's **Full screen** button if the browser did not enter full-screen automatically. Press F11 if using the default browser fallback.
7. The viewer automatically refreshes its iframe when Control Center obtains a replacement link.

## Desktop size behavior

The chosen dimensions are saved with that VPS and included in application state/migration backups. InstaBox's documented start operation leaves an already-running desktop unchanged. If the provider reports a different existing size, Control Center explains that the new size applies on a fresh desktop initialization. Control Center does not call undocumented resize/stop operations or restart the VPS to force a resolution change.

## Close and revoke remote access

Use **Close viewer & revoke links** to close the local viewer and revoke every outstanding desktop stream URL for that VPS. This does not stop the desktop process or change VPS lifecycle state. On normal application exit, active viewer sessions are also revoked. If Control Center crashes or Windows loses power, the provider link is still short-lived (up to 24 hours).

The remote desktop URL is a bearer credential. Control Center keeps it in memory and delivers it only to a local loopback viewer page. The workspace API key is never sent to the browser. Do not copy or share the control URL.

## Automatic remote-control link renewal

The viewer requests a 24-hour interactive link and renews it 5 minutes before expiry while the local viewer session is active. The wrapper checks the loopback session endpoint every 5 seconds and loads the new provider URL when it changes. Temporary renewal failures are shown in the viewer and retried; provider `Retry-After` delays are honored when supplied.

## Automatic SSH certificate renewal

The SSH alias itself does not expire. The provider-issued SSH certificate behind it does. For each real VPS with a managed alias and key pair, Control Center automatically renews the certificate when 2 hours or less remain, provided:

- The VPS is verified and freshly observed as `RUNNING`.
- Its workspace is enabled, connected and not rate-limited.
- No provider cooldown is active.

The same alias name and account-specific key pair are retained. Control Center writes the renewed certificate and updates the managed OpenSSH host block and gateway host CA trust. Use the same command as before, for example `ssh myvps1`.

If a VPS is paused/stopped/uncertain, renewal waits until it is verified running. A successful resume also triggers the existing certificate refresh path. Automatic renewal runs only while Control Center is running; no Windows scheduled task or service is installed.

## Troubleshooting

- **403 / insufficient scope:** the workspace key needs `machines:write` for desktop start/stream creation and SSH certificate issuance.
- **VPS not RUNNING:** resume it using the normal Control Center lifecycle workflow and wait for provider verification.
- **Desktop size unchanged:** the provider leaves an already-running desktop unchanged on repeated start requests. A fresh desktop initialization is required; Control Center will not restart the VPS automatically.
- **Link renewal failed:** check workspace connectivity, permissions, rate limits and VPS state. The viewer shows the error and retries using provider retry timing when available.
- **Browser not full screen:** use the viewer's Full screen button or F11.
- **SSH certificate did not renew:** verify the account is connected, the VPS is running, the SSH alias/key files exist and no cooldown/rate limit is active. The event history records renewal outcomes.
