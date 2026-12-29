# Product Requirements — InstaBox Control Center v2.1.3

## Goal

Ensure the requested desktop size is the active Xvnc output mode, not merely the X root framebuffer size.

## Root cause

v2.1.2 called `xrandr --fb WIDTHxHEIGHT` and parsed `Screen 0: current WIDTH x HEIGHT`. This can enlarge the root framebuffer while leaving the connected VNC output at its previous mode. The VNC viewer then continues receiving the smaller output and shows black unused space.

## Requirements

- Use InstaBox's documented desktop display `:1`.
- Query XRandR and find the connected output dynamically (normally `VNC-0`).
- Confirm the requested `WIDTHxHEIGHT` mode is available on that connected output.
- Apply the mode using `xrandr --output OUTPUT --mode WIDTHxHEIGHT --pos 0x0`.
- Query again and parse the active geometry from the connected output's line.
- Never treat `Screen 0: current` as proof that the connected VNC output has changed.
- Keep the remote viewer available on resize failure, but show the reported/actual mode and error.
- Include resolution information in the viewer's local status header and preserve it across stream-link renewal.
- Apply the resize before creating the new stream.
- Never restart or change the VPS lifecycle to resize the desktop.

## Acceptance criteria

- A framebuffer of 1920×1080 with an active VNC output of 640×480 is reported as 640×480, not success.
- A connected output with a 1920×1080 mode changes to that mode.
- The viewer status shows `Verified 1920×1080` only after active-output verification.
- If the mode is unavailable or rejected, the viewer reports the actual/reported dimensions and a warning.
- No lifecycle API calls are made during resolution adjustment.
