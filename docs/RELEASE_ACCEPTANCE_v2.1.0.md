# Release Acceptance — v2.1.0

## Automated gates
- [x] Full `go test ./...`
- [x] `go vet -unsafeptr=false ./...`
- [x] Targeted race tests for core and desktopviewer
- [x] Windows x64 GUI cross-build (`CGO_ENABLED=0`)
- [x] Windows x64 test-binary cross-compilation
- [x] Windows x64 vet
- [x] PE32+/AMD64 and SHA-256 verification

## InstaBox desktop API
- [x] Start request uses configured dimensions and `action: start`
- [x] Stream request uses `viewOnly: false` and 86400-second TTL
- [x] Invalid dimensions/TTL and insecure stream URLs are rejected
- [x] Paused, uncertain and demo VPSs do not trigger desktop API calls
- [x] Link rotation is reflected in the loopback viewer iframe
- [x] Provider Retry-After is honored
- [ ] Close revokes stream links without lifecycle operations
- [x] API key is not sent to the browser or persisted with the stream URL

## SSH certificate renewal
- [x] Renewal starts at or inside the 2-hour expiry window
- [x] Renewal is skipped for paused, stale, disabled, rate-limited or cooldown VPSs
- [x] Existing alias name and account-scoped key remain unchanged
- [x] Managed SSH config and host CA trust are updated
- [x] Provider Retry-After/cooldown and retry backoff are respected
- [x] Successful resume continues to refresh certificates

## Windows/external acceptance
- [ ] Windows 11 visual/keyboard/DPI QA at 100%, 125%, 150% and 200%
- [ ] Microsoft Edge full-screen app-mode test
- [ ] Chrome app-mode and default-browser fallback test
- [ ] Live InstaBox desktop start, interactive stream, iframe and renewal test
- [ ] Test configured dimensions on a fresh desktop and confirm existing desktop behavior
- [ ] Verify remote viewer close and application exit revoke links
- [ ] Verify SSH certificate renewal against a real VPS near expiry
- [ ] Encrypted migration backup/restore preserves per-machine desktop dimensions
- [ ] 72-hour stability soak

## Known provider limitation
InstaBox documents desktop dimensions on the desktop-start operation and states that a running desktop is left alone on repeated start calls. No undocumented resize/stop endpoint is used. Changing an existing desktop's dimensions therefore requires a fresh desktop initialization through a provider-supported workflow.
