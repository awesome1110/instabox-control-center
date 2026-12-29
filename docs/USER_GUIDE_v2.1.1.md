# User Guide — v2.1.1 Remote Desktop Window & Full-Screen Modes

## Open the remote desktop

1. Open **Remote desktop** in the sidebar.
2. Select a real InstaBox VPS that is verified `RUNNING`.
3. Choose one of the desktop dimension presets or enter a custom width and height.
4. Select **Open desktop viewer**.
5. Control Center starts/inspects the provider-managed desktop, requests an interactive stream URL, and opens a local loopback viewer in a normal resizable Edge or Chrome app window when available.

The application does not launch the browser in forced full-screen mode. The viewer starts windowed so you can move, resize, minimize or maximize it like a normal Windows window.

## Switch between windowed and full-screen

- Select **Enter full screen** in the viewer toolbar to use the entire display.
- Select **Switch to windowed mode** to return to the same resizable app window.
- The toolbar button label updates automatically when the browser reports a full-screen change.
- Escape exits page full-screen when the wrapper has keyboard focus. F11 and Alt+Enter are also handled when the wrapper receives those keys.
- If the browser blocks the Fullscreen API, use the normal Windows maximize/restore controls.

Switching display mode does not reload the desktop iframe, create a new provider link, revoke the current link or change VPS lifecycle state. The desktop session and automatic link renewal continue uninterrupted. Use **Close viewer & revoke links** only when you intend to end remote access.

## Desktop dimensions

- Width: 800–2560 pixels.
- Height: 600–1600 pixels.
- Presets and custom dimensions are saved per VPS and included in the normal encrypted migration state.
- InstaBox applies dimensions when it starts a desktop. A repeated start call leaves an already-running desktop unchanged; Control Center does not use undocumented resize/stop operations or restart the VPS to force a size change.

## Stream response validation

Control Center accepts the documented `{url, expiresAt}` stream response and common response envelopes. Expiry can be an RFC3339 timestamp or a Unix seconds/milliseconds value. It still requires an absolute HTTPS URL, a valid hostname, no embedded username/password, and an expiry in the future. HTTPS URLs with fragments are accepted because fragments can be part of a valid browser viewer URL.

Validation errors are specific but never include the bearer URL. If the viewer still fails, open **Diagnostics & updates**, export a redacted diagnostic bundle, and provide the exact error text. Do not copy or share the provider stream URL.

## Security and lifecycle

- Provider stream URLs are bearer credentials held in memory only.
- The workspace API key is never sent to the browser.
- The local wrapper binds to `127.0.0.1` on a random port and random path.
- Switching between windowed and full-screen does not revoke the link.
- Closing the viewer revokes provider links without pausing, resuming or stopping the VPS.
- The selected VPS must already be verified `RUNNING`; remote desktop never wakes a paused machine.
