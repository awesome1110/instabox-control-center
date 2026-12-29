# UI Style Audit — v1.9.0 Backup Manager

## Layout and hierarchy
- Added Backup Manager as a first-class sidebar page using the existing page header, glyph, panel, status-pill and button primitives.
- The page groups automatic policy, interval, retention, last/next run, actions and snapshot catalog into vertically ordered panels.
- Action buttons reflow from one row to two rows at narrower content widths.
- Snapshot entries use a fixed icon slot and aligned metadata/value columns consistent with the rest of the native Win32/GDI interface.

## Interaction states
- Automatic backups are visibly ON/OFF; selected interval and retention choices use the existing active-button treatment.
- Busy, success, verification failure and restore outcomes are surfaced in the status area.
- Restore requires the existing confirmation modal and creates a verified safety snapshot first.
- The page explains that database-only snapshots do not contain API credentials or SSH private keys.

## External visual acceptance
- Review at 100%, 125%, 150% and 200% Windows DPI.
- Check narrow window layout, sidebar compaction, long backup names, status text clipping, keyboard-only navigation, high-contrast mode and light theme on Windows 11.
