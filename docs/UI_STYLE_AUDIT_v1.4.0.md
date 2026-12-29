# UI Style Audit — v1.4.0 Automation Center

## Changes
- Replaced the generic Scheduled tasks navigation label with **Automation Center** and added a separate **Automation History** destination.
- Added compact summary cards for active, paused, completed and needs-review schedules.
- Added a persistent global automation status control with clear active/paused colors.
- Added two-column reusable template cards with consistent title, description and action alignment.
- Retained the custom schedule builder with responsive compact controls.
- Reworked schedule rows to align task name, recurrence, next-run time, last result and per-task controls.
- Added a searchable history view and CSV export action.

## Responsive considerations
- Template cards use two columns and compact their text/action areas at narrower widths.
- Custom schedule inputs reflow to compact fields below the wide-layout breakpoint.
- The schedule list remains independently scrollable through the existing wheel interaction.
- History rows use bounded columns for timestamp, task/action and result.

## Manual Windows visual acceptance required
- Check the Automation Center at 100%, 125%, 150% and 200% DPI.
- Check 720p/short-height windows to ensure schedule rows remain reachable by scrolling.
- Check long VPS names, template descriptions, IANA time zones and long error messages for clipping.
- Check dark, light and high-contrast themes, keyboard focus order and button hit targets.
