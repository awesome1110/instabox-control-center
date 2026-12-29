# Implementation Status — v2.1.2

## Implemented
- Added a bounded InstaBox machine exec API adapter for the documented `POST /v1/machines/{id}/exec` endpoint.
- Added live XRandR resize against the provider desktop display `:1`.
- The resize command uses validated integer dimensions only and has a 20-second command timeout.
- Reads `xrandr --current` and verifies the actual framebuffer dimensions.
- Applies the resize on every desktop open; a matching resolution is a no-op at the X server.
- Does not restart the VPS or terminate the desktop process.
- Viewer still opens if resize fails, but the UI reports the actual size and a warning rather than claiming success.
- Displays resolution verification alongside active remote-link status.
- Adds requested/actual resolution and resize failure to Activity history.
- Preserves link renewal, full-screen/windowed switching, SSH certificate renewal and lifecycle safeguards.

## Automated validation
- Full Go unit tests.
- Go vet.
- Targeted core and desktopviewer race tests.
- Windows x64 GUI build.
- Windows x64 test-binary cross-compilation.
- Windows x64 vet.
- PE architecture and SHA-256 checks.
- Source archive integrity.

## External acceptance still required
- Live InstaBox test on a VPS whose desktop is already running at 1280×800.
- Confirm `xrandr --fb` changes it to 1920×1080.
- Confirm the remote viewer receives the new framebuffer geometry.
- Test custom dimensions and the 2560×1440 preset.
- Test unsupported display behavior and confirm no lifecycle operation is sent.
- Windows browser/DPI acceptance, encrypted migration restore and 72-hour stability soak.
