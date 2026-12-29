# User Guide — v2.1.2 Remote Desktop Resolution Fix

## Set the actual Linux desktop resolution

1. Open **Remote desktop** in InstaBox Control Center.
2. Select a real VPS that is verified `RUNNING`.
3. Choose a preset or enter custom dimensions:
   - Width: 800–2560 pixels
   - Height: 600–1600 pixels
4. Click **Open desktop viewer**.
5. Control Center calls InstaBox's documented desktop-start endpoint.
6. It then applies the requested framebuffer size to the existing X display `:1` using the machine exec API:
   `xrandr --fb WIDTHxHEIGHT`
7. It reads `xrandr --current` and verifies the actual dimensions before opening the viewer.
8. The Remote desktop page displays the verified actual size or a clear warning with the size reported by the machine.

## Why this was necessary

InstaBox's `desktop.start({ width, height })` is safe to call repeatedly, but it deliberately leaves an already-running desktop unchanged. The default Firecracker desktop is commonly 1280×800. Therefore, sending 1920×1080 to `desktop.start` does not guarantee an existing display changes to 1920×1080.

Control Center v2.1.2 now applies the size to the live Xvnc/RandR display and verifies it. It does not restart the VPS or stop the desktop process. Open applications remain running, although they may adapt their windows to the new screen geometry.

## Desktop resolution versus viewer scaling

These are separate settings:

- **Remote desktop resolution** changes the Linux display framebuffer, such as 1920×1080.
- **Windowed/full-screen mode** changes the size of the Windows viewer window.
- The viewer may scale the remote image to fit its window, but scaling does not change the remote desktop resolution.

## Failure behavior

The viewer can still open if the display resize command fails. Control Center shows the actual dimensions when it can read them, along with a warning explaining why the requested size was not applied.

Possible causes include:
- The template does not provide `xrandr`.
- The desktop display is not accessible on `:1`.
- The X server refuses the requested framebuffer size.
- The workspace key lacks `machines:write` permission for machine exec.

Control Center does not restart the VPS, terminate the desktop, or run an undocumented provider resize endpoint as a fallback.

## Security and lifecycle

- Requires a real, verified `RUNNING` VPS.
- Uses the selected workspace's existing API key with the documented machine exec endpoint.
- The command contains only validated numeric width/height values.
- Does not send the API key to the browser.
- Does not create a public VNC port.
- Does not resume paused VPSs or bypass cooldowns.
- Does not change the existing remote-link renewal, SSH certificate renewal, or window/full-screen behavior.
