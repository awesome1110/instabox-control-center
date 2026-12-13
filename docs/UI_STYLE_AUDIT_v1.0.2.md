# UI Style Audit — v1.0.2

## Source review findings

The v1.0.1 glyph helper accepted a top-left point and icon font size, then silently expanded the drawing rectangle to `size + 8`. Several call sites also pre-offset the y-coordinate. The resulting visual center therefore differed from the center of the accompanying text rectangle. The mismatch was especially visible in navigation rows and icon-led content cards.

## v1.0.2 changes

1. Replaced the implicit glyph rectangle with `glyphCentered(x, y, w, h, size, code, color)`.
2. The icon drawing rectangle now uses the exact explicit logical bounds supplied by each layout.
3. Segoe MDL2 glyphs are centered horizontally and vertically with the same Win32 text-layout behavior used by the text renderer.
4. Icon font size is capped by the available slot height, preventing oversized glyphs in compact rows.
5. Updated every existing icon call site: product branding, navigation, page heading, workspace usage, cooldown manager, SSH aliases, setup warnings, empty states and machine rows.
6. Preserved the current page structure, action handlers, data flow, themes, DPI scaling, focus navigation and live-write behavior.

## Visual QA still required

This source review and successful build checks do not replace running the application on Windows. Inspect all pages at 100%, 125%, 150% and 200% scaling; check collapsed navigation, window resizing, multi-monitor DPI changes, light/dark themes and Windows high contrast.
