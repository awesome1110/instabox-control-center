# Implementation Status — v2.1.3

## Implemented
- Replaced framebuffer-only `xrandr --fb` with connected-output mode selection via `xrandr --output OUTPUT --mode WIDTHxHEIGHT --pos 0x0`.
- Finds the connected output dynamically on X display `:1`.
- Confirms the requested mode exists before applying it.
- Verifies the active output geometry from the connected output line, not the root screen size.
- Reports the active mode and failure reason accurately.
- Adds reported/verified display geometry and warnings to the local viewer header.
- Preserves the display status across automatic stream renewal.
- Preserves the running VPS and existing desktop process.

## Automated validation
- Full Go unit tests.
- Go vet.
- Targeted core and desktopviewer race tests.
- Windows x64 GUI build.
- Windows test-binary cross-compilation.
- Windows x64 vet.
- PE32+/AMD64 and SHA-256 verification.
- Source archive integrity.

## External acceptance still required
- Live InstaBox VPS with active VNC output at a small size.
- Change to 1920×1080 and confirm the connected VNC output reports 1920×1080.
- Confirm the remote viewer receives the new desktop-size update and fills the viewport as expected.
- Test other presets/custom sizes and unsupported modes.
- Windows visual/browser/DPI testing, migration restore and 72-hour stability soak.
