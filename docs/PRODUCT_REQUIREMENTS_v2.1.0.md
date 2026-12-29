# Product Requirements — InstaBox Control Center v2.1.0

## Goal

Add a first-party InstaBox remote desktop workflow with a full-screen Windows viewer, per-VPS desktop dimensions, renewable remote-control links and automatic renewal of managed SSH certificates. Preserve all v2.0.0 application and VPS safeguards.

## Remote Desktop Manager

- Use the documented InstaBox desktop start endpoint with `action: start`, `width`, and `height`.
- Support width 800–2560 pixels and height 600–1600 pixels.
- Provide presets 1280×800, 1600×900, 1920×1080 and 2560×1440, plus custom dimensions.
- Persist the selected dimensions in the machine's application state so they survive restart and encrypted migration.
- Require a real, provider-backed VPS with a verified `RUNNING` state and an enabled workspace credential.
- Never start/resume a paused VPS, bypass cooldowns, install a separate VNC server, or expose a public VNC port.
- Create an interactive provider desktop stream with a 24-hour requested TTL.
- Open a loopback-only local viewer wrapper in Edge/Chrome app mode and request full-screen presentation; provide an in-page Full screen control and reconnect control.
- Keep the provider's bearer stream URL in memory only. Do not persist or log it and never pass the workspace API key to the browser.
- Renew the stream 5 minutes before expiry. The local viewer checks the loopback session endpoint and reloads its iframe when a replacement URL is ready.
- Retry transient renewal failures; honor provider `Retry-After` when returned. Show renewal errors in the viewer.
- Close the local viewer and revoke provider stream links when the user closes the viewer or exits the application normally.
- Revocation must not stop the desktop process or change VPS lifecycle state.

## Desktop dimension limitation

The documented InstaBox start operation is idempotent and leaves an already-running desktop alone. Selected dimensions are sent when starting the desktop and are persisted per VPS. If the provider reports an existing desktop size that differs, explain that the selected size takes effect on a fresh desktop initialization. Do not invent an undocumented resize/stop endpoint or restart a VPS to force a size change.

## SSH Certificate Auto-Renewal

- The local SSH alias is a persistent OpenSSH `Host` name; the short-lived provider certificate is the expiring credential.
- For machines with a managed alias and key pair, automatically request a replacement certificate when the existing certificate has 2 hours or less remaining (or expiry is missing).
- Only renew for a verified, fresh `RUNNING` VPS with an enabled, non-rate-limited workspace credential and no active provider cooldown.
- Keep the alias string and account-scoped key pair unchanged.
- Rewrite the managed SSH config and host CA trust with provider-returned host/port/user/certificate values.
- Respect API retry/cooldown information and use a 5-minute retry delay by default after transient failures.
- Do not issue certificates for paused/stopped/uncertain machines. Existing successful-resume renewal remains in place.
- Do not install a Windows scheduled task or background service; renewal runs only while Control Center is running.

## Security and lifecycle

- Remote desktop stream URLs are bearer credentials and are not persisted.
- The local viewer server binds only to `127.0.0.1` on an ephemeral port and uses a cryptographically random path token.
- Validate the provider stream URL as HTTPS and reject userinfo/fragments.
- The browser receives only the temporary stream URL, never the API key.
- Remote desktop actions do not send lifecycle operations.
- All existing confirmation gates, provider-authoritative cooldowns, ambiguous-operation non-replay, live-write startup behavior, foreground-only metrics monitoring, backups, automation and update-signature checks remain unchanged.

## Acceptance criteria

- Desktop API request carries configured width/height and stream request uses `viewOnly: false`, `ttlSeconds: 86400`.
- Desktop access is rejected for paused, uncertain or demo machines without making provider requests.
- Viewer wrapper is loopback-only, full-screen capable and refreshes the iframe when the stream URL rotates.
- Closing the viewer revokes links but does not stop or pause the VPS.
- SSH auto-renew runs only within the 2-hour window for eligible machines and preserves the alias.
- API rate-limit retry delay is honored.
- Desktop dimensions persist in machine state and encrypted migration snapshot.
- Full Go tests, vet, targeted race tests and Windows x64 cross-build pass.
- Live Windows browser and provider acceptance remain external release gates.
