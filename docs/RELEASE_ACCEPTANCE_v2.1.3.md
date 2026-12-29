# Release Acceptance — v2.1.3

## Automated gates
- [x] Full Go unit tests
- [x] Go vet
- [x] Targeted core/desktopviewer race tests
- [x] Windows x64 GUI build
- [x] Windows x64 test-binary cross-compilation
- [x] Windows x64 vet
- [x] PE32+/AMD64 and SHA-256 verification
- [x] Connected-output mode selection command test
- [x] Root framebuffer versus active-output mismatch regression test
- [x] Unavailable-mode and actual-mode reporting tests
- [x] Viewer status metadata and renewal-preservation tests
- [x] Node viewer-script syntax check
- [x] ZIP integrity

## External acceptance
- [ ] Live InstaBox exec command on a verified running VPS
- [ ] Active Xvnc output changes to 1920×1080
- [ ] Viewer receives the new framebuffer geometry
- [ ] Remote desktop content fills the available viewer area appropriately
- [ ] Unsupported mode reports actual resolution and does not restart VPS
- [ ] Windows visual/browser/DPI testing
- [ ] Encrypted migration restore
- [ ] 72-hour stability soak

## Security and lifecycle invariants
- [x] Workspace key remains server-side and is not sent to browser content
- [x] Dimensions are range-validated before command construction
- [x] No public VNC port is created
- [x] No VPS lifecycle API operation is used for desktop resolution
- [x] Stream URL remains memory-only
