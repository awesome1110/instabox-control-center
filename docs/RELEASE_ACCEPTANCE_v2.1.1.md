# Release Acceptance — v2.1.1

## Automated gates
- [x] Full Go unit tests
- [x] Go vet
- [x] Targeted race tests for core and desktopviewer
- [x] Windows x64 GUI cross-build
- [x] Windows x64 test-binary cross-compilation
- [x] Windows x64 vet
- [x] PE32+/AMD64 and SHA-256 verification
- [x] Wrapped stream response and expiry parsing tests
- [x] HTTPS fragment URL acceptance test
- [x] Window/full-screen toggle behavior test

## External acceptance
- [ ] Live InstaBox desktop stream request and iframe display
- [ ] Edge app window opens windowed and is resizable
- [ ] Full-screen button enters page full-screen
- [ ] Windowed-mode button returns to the same window without reconnecting
- [ ] Escape/F11/Alt+Enter behavior where browser focus permits
- [ ] Chrome and default-browser fallback testing
- [ ] Common DPI and multi-monitor Windows testing
- [ ] Live SSH certificate renewal near expiry
- [ ] Encrypted migration restore
- [ ] 72-hour stability soak

## Security invariants
- [x] HTTPS required; HTTP rejected
- [x] URL user-info rejected
- [x] Missing/expired stream expiry rejected
- [x] Provider bearer URL is not included in validation errors
- [x] Provider URL remains in memory only
- [x] Workspace API key is not sent to the browser
- [x] Viewer server binds only to loopback
- [x] Switching display mode does not revoke links or change VPS lifecycle state
