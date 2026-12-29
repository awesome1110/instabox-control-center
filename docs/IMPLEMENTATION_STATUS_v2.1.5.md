# Implementation Status — v2.1.5

## Implemented
- `AlwaysOnDryRun` machine field and `Engine.SetAlwaysOnDryRun`.
- `alwaysOnDueLocked` logs a single dry-run event per pause and never returns the machine for resume; dry run needs no live-write authorization.
- Runtime & cooldown page: **Switch to dry run / Switch to live** button and a "DRY RUN" label on the always-on toggle.
- Dry run is cleared when always-on is disabled and on backup restore.
- gofmt alignment fix in the Machine struct.

## Automated validation
- Full Go unit tests, including `TestAlwaysOnDryRunNeverSendsAndLogsOncePerPause`.
- Go vet, Windows x64 GUI build, SHA-256.

## External acceptance still required
- Live machine: dry-run event appears once after a real max-runtime pause and cooldown, and nothing is sent.
- Switching to live then resumes once.
- Confirm InstaBox's terms permit automatic resume after cooldown.
- Windows visual/DPI check of the new button.
