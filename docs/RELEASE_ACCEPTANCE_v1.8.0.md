# Release Acceptance — v1.8.0

## Automated gates
- [x] `go test ./...`
- [ ] `go vet -unsafeptr=false ./...`
- [ ] `go test -race ./...` (timed out after partial results; targeted critical-package race tests passed)
- [x] Windows x64 GUI build (`CGO_ENABLED=0`)
- [x] Windows test-binary cross-compilation for critical packages
- [x] Windows x64 vet
- [x] PE signature and AMD64 machine type `0x8664`
- [x] SHA-256 sidecar matches executable

## Windows acceptance
- [ ] Operation filters/counts match saved operations
- [ ] Operation search is local and independent of VPS inventory search
- [ ] Ctrl+F focuses Operation Queue search
- [ ] Long VPS names and error strings do not overlap controls
- [ ] Keyboard-only navigation and high-contrast mode work
- [ ] DPI checks at 100%, 125%, 150% and 200%

## Live provider and recovery acceptance
- [ ] Check status performs read-only reconciliation only
- [ ] Ambiguous operation is never replayed as a lifecycle POST
- [ ] Terminal failure does not display an invalid reconciliation action
- [ ] Provider cooldown and rate-limit times remain provider-authoritative
- [ ] Encrypted v1.7.0 backup restores accounts, schedules, SSH settings and alert thresholds
- [ ] 72-hour stability soak completes without unexplained persistence errors
