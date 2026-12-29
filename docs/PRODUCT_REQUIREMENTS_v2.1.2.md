# Product Requirements — InstaBox Control Center v2.1.2

## Goal

Correct the mismatch between the configured desktop dimensions and the actual Linux display resolution while preserving existing VPS lifecycle and remote-access safeguards.

## Root cause

The previous implementation sent the requested width and height to InstaBox's desktop-start endpoint. That endpoint is intentionally idempotent: it leaves an already-running desktop at its current geometry. A saved per-VPS preference therefore did not resize an existing display.

## Requirements

- Continue calling the documented desktop-start endpoint with validated dimensions.
- Apply the requested framebuffer size to the live X display `:1` using the documented machine exec capability and XRandR.
- Use only numeric, range-validated dimensions in the generated command.
- Verify the actual framebuffer using `xrandr --current`.
- Treat the actual queried size as authoritative; never label a requested size as successful without verification.
- Keep the remote viewer available if resize fails, but show a clear warning and actual dimensions where available.
- Display resolution status in the Remote desktop page and record requested/actual size and any failure in Activity history.
- Apply resolution before creating/opening the new remote stream so the viewer sees the changed framebuffer from its first connection.
- Never restart, stop, pause, resume or otherwise change the VPS lifecycle just to change desktop resolution.
- Do not install additional VNC servers or expose a public VNC port.
- Keep provider bearer URLs in memory only; never expose workspace API keys to browser content.
- Preserve windowed/full-screen switching and automatic remote-control link renewal.

## Bounds

- Width: 800–2560 px.
- Height: 600–1600 px.
- Machine exec timeout: 20 seconds for the bounded display adjustment.

## Failure handling

If the command API, XRandR, display access or framebuffer verification fails:
- retain the original provider-reported geometry where available;
- show the failure and actual dimensions if the query returned them;
- do not claim the requested resolution was applied;
- do not restart the VPS or desktop;
- allow the user to keep using the viewer at the actual resolution.

## Acceptance criteria

- A running desktop at 1280×800 can be changed to 1920×1080 without a VPS restart when Xvnc/RandR accepts the request.
- A request for an already-current resolution is idempotent.
- An unsupported resize returns a warning and the actual current size.
- Paused, uncertain or demo machines remain blocked.
- No lifecycle API calls are made during resolution adjustment.
