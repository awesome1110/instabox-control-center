# UI Style Audit — v2.0.0

## Diagnostics & updates
- Added an application update manager heading with the current application version.
- Release card presents version, channel, publication date, optional signed size and SHA-256.
- Primary action is **Download & verify**; it is only actionable when a newer signed version is available.
- Download progress and completion/failure status appear in a dedicated status panel.
- **Open staging folder** exposes the verified installer location without executing it.
- Manual verification of a separately downloaded EXE now checks both SHA-256 and Windows x64 PE format.
- A persistent caution explains the encrypted-backup-before-install requirement and manual installation behavior.

## Visual acceptance still required
- Check the release card at narrow and wide content widths.
- Check 100%, 125%, 150% and 200% Windows scaling.
- Check keyboard focus order and text clipping with long release notes.
- Check download progress and failure states with a slow connection and a cancelled request.
