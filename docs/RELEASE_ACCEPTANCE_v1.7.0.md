# v1.7.0 Release Acceptance Checklist

## Automated
- [x] `go test ./...`
- [x] `go vet -unsafeptr=false ./...`
- [x] Selected race tests for preflight and diagnostics
- [x] Windows x64 GUI cross-build
- [x] Windows x64 test-binary cross-build for core/preflight/diagnostics
- [x] PE AMD64 machine type verification
- [x] SHA-256 sidecar verification

## Windows 11 manual
- [ ] Run local preflight with a healthy app data directory and confirm PASS rows.
- [ ] Confirm missing OpenSSH and missing SSH config produce warnings, not crashes.
- [ ] Confirm a stuck operation is reported for review and is never replayed.
- [ ] Confirm preflight makes no provider requests and no lifecycle writes.
- [ ] Export diagnostics v2 and inspect workspace/machine/operation anonymization and secret redaction.
- [ ] Test Diagnostics & updates layout and keyboard navigation at 100%, 125%, 150% and 200% DPI.
- [ ] Restore an encrypted v1.6.0 backup and verify all existing settings.
- [ ] Complete a 72-hour stability soak.
