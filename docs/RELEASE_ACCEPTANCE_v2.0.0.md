# Release Acceptance — v2.0.0

## Automated gates
- [x] `go test ./...`
- [x] `go vet -unsafeptr=false ./...`
- [x] Targeted race tests for update/core/appmanage
- [ ] Full repository race suite (portable package race run exceeded the execution window)
- [x] Windows x64 GUI cross-build (`CGO_ENABLED=0`)
- [x] Windows test-binary cross-compilation for update, core, appmanage and portable
- [x] PE AMD64 verification and SHA-256 sidecar verification after final packaging

## Secure update manager
- [x] HTTPS-only artifact URL and redirect validation
- [x] Bounded streaming download (128 MiB maximum)
- [x] Optional signed artifact size validation
- [x] SHA-256 validation before promotion
- [x] Windows PE32+/AMD64 validation before promotion
- [x] Same-directory temporary file and atomic promotion
- [x] Failed downloads are not promoted
- [x] Existing staged file reused only after re-verification
- [x] Manual installation only; running EXE is never replaced
- [ ] Real signed-feed and publisher artifact download

## Windows/external acceptance
- [ ] UI/keyboard/DPI QA at 100%, 125%, 150% and 200%
- [ ] Install v2.0.0 over v1.9.0 on Windows 11
- [ ] Encrypted migration backup/restore after upgrade
- [ ] Confirm credentials, SSH identities, schedules and backup policy
- [ ] 72-hour stability soak
