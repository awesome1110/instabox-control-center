# Release Acceptance — v2.1.5

## Automated gates
- [x] Full Go unit tests
- [x] Go vet
- [x] Windows x64 GUI build
- [x] SHA-256 generated
- [x] Dry-run regression test (never resumes, one event per pause, no attempts counted)
- [x] v2.1.4 always-on regression test still passes

## External acceptance
- [ ] Dry-run event seen once on a live machine after real cooldown; no Resume sent
- [ ] Switch to live resumes once
- [ ] Windows visual/DPI testing of the two always-on buttons
- [ ] Encrypted migration restore clears always-on and dry run
- [ ] InstaBox terms of service confirmed to permit automatic resume after cooldown

## Safety invariants
- [x] Dry run never sends a lifecycle request
- [x] Live-mode safeguards unchanged from v2.1.4
