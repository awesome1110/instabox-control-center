# Release Acceptance — v1.9.0

## Automated gates
- [x] `go test ./...`
- [x] `go vet -unsafeptr=false ./...`
- [x] Targeted race tests for appmanage/core/portable; full race suite attempted but exceeded the execution window
- [x] Windows x64 GUI build (`CGO_ENABLED=0`)
- [x] Windows test-binary cross-compilation for core/appmanage
- [x] Windows x64 vet
- [x] PE signature and AMD64 machine type `0x8664`
- [x] SHA-256 sidecar matches executable

## Backup policy and integrity
- [ ] Automatic backups disabled by default
- [ ] Enable/disable and interval/retention policy persist across restart
- [ ] Due-time logic creates one snapshot after downtime, without catch-up bursts
- [ ] Failed backup does not promote an incomplete file and retries no sooner than one hour
- [ ] SQLite `quick_check` and app-state validation pass on Windows
- [ ] Retention deletes only old `auto-backup-*.sqlite3` files
- [ ] Manual and pre-restore safety snapshots remain untouched by retention
- [ ] Restore creates and verifies safety copy before attempting restore
- [ ] Restore is rejected while active lifecycle operations exist
- [ ] Database-only limitation is visible; encrypted migration backup still preserves credentials/SSH identities

## Windows and external acceptance
- [ ] Backup Manager visual/keyboard/DPI checks at 100%, 125%, 150% and 200%
- [ ] Verify newest snapshot on a real Windows 11 installation
- [ ] Restore a test snapshot and verify workspace/schedule/SSH settings
- [ ] Encrypted migration backup/restore remains compatible with v1.8.0 data
- [x] Unit tests verify migration backup policy fields and compatibility with old backups; Windows migration restore remains external
- [ ] 72-hour stability soak completes without unexplained persistence errors
