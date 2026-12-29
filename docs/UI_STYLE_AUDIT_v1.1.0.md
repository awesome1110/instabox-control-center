# UI Style Audit — v1.1.0

## Dashboard hierarchy

- Replaced the four static Overview values with a two-tier fleet summary: core fleet KPIs and operational readiness indicators.
- Metric cards use the shared panel palette, explicit centered icon slots and matching label/value alignment.
- KPI cards expose the same navigation behavior to mouse and keyboard users.
- Quick actions use the shared button renderer and are laid out in six, three or two columns based on available width.
- Workspace status and attention rows use consistent panel spacing and restrained status colors.

## VPS inventory

- Added a separate quick-filter row beneath search and provider-state filters.
- Six controls reflow to three or two columns on narrower windows.
- Active filters use the existing primary-button state treatment.
- Quick filters use the core saved-view filter implementation to keep search/state/favorite/cooldown/stale/pending/SSH-ready semantics consistent.
- Stale inventory uses one shared 45-second observation-age rule across the dashboard, Fleet health and quick filters.

## Scroll and focus

- Overview now offsets content by the shared scroll position.
- Off-screen KPI cards are excluded from the focus list and hit map.
- Navigation actions reset scroll to the top of their destination page.

## Visual acceptance still required

Run the application on Windows 11 at 100%, 125%, 150% and 200% scaling. Inspect card alignment, quick-filter wrapping, narrow windows, high contrast, keyboard focus, scrolling and monitor DPI transitions. Source review and cross-compilation do not replace visual testing on Windows.
