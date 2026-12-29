# Implementation Status — v2.1.0

## Implemented
- New Remote desktop sidebar page with per-VPS selection, preset/custom dimensions and full-screen launch.
- Desktop dimensions persisted in the machine state (and therefore included in the normal encrypted migration state snapshot).
- InstaBox desktop start and stream API clients with dimension/TTL bounds and HTTPS URL validation.
- Interactive 24-hour stream links; no separate TigerVNC server, public VNC port or API key in browser.
- Loopback-only viewer wrapper with random URL path, iframe, full-screen button, reconnect button and no-store session endpoint.
- Automatic link renewal 5 minutes before expiry; wrapper reloads the iframe when a new URL is available.
- Provider Retry-After handling in remote link renewal.
- Normal close/application exit revokes active stream URLs.
- Automatic SSH certificate renewal inside the 2-hour window for fresh, verified, running machines with managed aliases; alias and key remain stable while certificate and host config are refreshed.
- Automatic SSH renewal retry/backoff and event history.

## Validation run in this build environment
- Full Go unit tests: PASS.
- Static analysis (`go vet -unsafeptr=false ./...`): PASS.
- Targeted race tests (`internal/core`, `internal/desktopviewer`): PASS.
- Windows x64 GUI cross-build: PASS.

## Not claimed / external gates
- Windows visual/DPI and browser app-mode testing.
- Real InstaBox API acceptance for desktop start, stream creation, renewal and revocation.
- Real SSH certificate auto-renewal near expiry.
- Existing-desktop dimension behavior on a live provider response.
- Encrypted migration restore on Windows and 72-hour stability soak.

## Known limitation
The provider documents desktop dimensions on start and leaves an already-running desktop alone. Control Center persists the requested size and applies it when starting a fresh desktop; it does not use undocumented resize endpoints or restart the VPS to force a size change.
