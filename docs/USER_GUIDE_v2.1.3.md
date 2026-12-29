# User Guide — v2.1.3 Active VNC Output Resolution

## Set the actual remote desktop resolution

1. Open **Remote desktop** in InstaBox Control Center.
2. Select a real VPS that is verified `RUNNING`.
3. Select **1920 × 1080** or another supported preset/custom size.
4. Click **Open desktop viewer**.
5. Control Center starts/checks the InstaBox desktop on X display `:1`.
6. It queries the connected XRandR output (normally `VNC-0`), confirms the requested mode is listed, and applies it with:
   `xrandr --output VNC-0 --mode 1920x1080 --pos 0x0`
7. It queries the output again and verifies the active mode before creating the remote stream.
8. The viewer header shows the reported or verified display dimensions and any resolution warning.

## Why v2.1.2 was insufficient

v2.1.2 used `xrandr --fb WIDTHxHEIGHT`. That can change the X root framebuffer size while leaving the connected VNC output at its old mode. The screen can therefore report a 1920×1080 framebuffer while the VNC output still sends a small 640×480 image, leaving black unused space in the viewer.

v2.1.3 selects the active connected output mode itself and checks that output's current geometry. It does not treat `Screen 0: current` as proof of the active VNC mode.

## Failure behavior

If the requested mode is not available, the output cannot be changed, or verification fails:
- Control Center does not claim success.
- The viewer can still open at the available/reported resolution.
- The viewer header shows the reported size and a resolution warning.
- No VPS stop/start/restart/pause/resume operation is sent.

## Security and lifecycle

- Uses the selected workspace's `machines:write` permission through InstaBox's machine exec endpoint.
- Uses only validated numeric dimensions.
- Uses X display `:1` and the connected Xvnc output.
- Does not expose a public VNC port or send the workspace API key to browser content.
- Does not restart the VPS or terminate the desktop session.
- Existing stream renewal and window/full-screen switching remain unchanged.
