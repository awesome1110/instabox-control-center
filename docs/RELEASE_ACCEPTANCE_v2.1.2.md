# Release Acceptance — v2.1.2

## Automated gates
- [x] Full Go unit tests
- [x] Go vet
- [x] Targeted race tests for core and desktopviewer
- [x] Windows x64 GUI build
- [x] Windows x64 test-binary cross-compilation
- [x] Windows x64 vet
- [x] PE32+/AMD64 and SHA-256 verification
- [x] Machine exec request/body/response tests
- [x] XRandR resize command and actual-size parser tests
- [x] Mismatch and unsupported-resize tests
- [x] Core integration test proves an existing 1280×800 display is adjusted to the requested size without lifecycle API calls
- [x] ZIP integrity

## External acceptance
- [ ] Live InstaBox API command execution on a running VPS
- [ ] Actual Xvnc/RandR resize to 1920×1080
- [ ] Viewer shows the new framebuffer dimensions
- [ ] Custom and maximum supported dimensions
- [ ] Resize failure reports actual size and does not restart the VPS
- [ ] Windows visual/browser/DPI testing
- [ ] Encrypted migration restore
- [ ] 72-hour stability soak

## Security and lifecycle invariants
- [x] Workspace API key remains server-side and is never sent to browser code
- [x] Machine exec is called only for a real, verified RUNNING VPS
- [x] Width and height are validated before command construction
- [x] No public VNC port is created
- [x] No stop/start/suspend/resume API calls are made during resolution adjustment
- [x] Bearer stream URL remains memory-only
