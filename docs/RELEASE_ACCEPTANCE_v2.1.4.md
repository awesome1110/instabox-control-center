# Release Acceptance — v2.1.4

## Automated gates
- [x] Full Go unit tests
- [x] Go vet
- [x] Windows x64 GUI build
- [x] SHA-256 generated
- [x] Always-on regression test (cooldown, settle delay, spacing, attempt cap)

## External acceptance
- [ ] Live machine resumed once after the real provider cooldown ended
- [ ] No Resume sent while a cooldown was active
- [ ] Always-on disables itself after 3 failed attempts
- [ ] Windows visual/DPI testing of the new button
- [ ] Encrypted migration restore clears the flag
- [ ] InstaBox terms of service confirmed to permit automatic resume after cooldown
- [ ] Long stability soak

## Safety invariants
- [x] No Resume while a known cooldown is active
- [x] No pause/resume cycling, pings or artificial activity
- [x] Attempts spaced at least 5 minutes apart and capped at 3
- [x] Live writes must be enabled for the session
- [x] Flag is cleared on backup restore
