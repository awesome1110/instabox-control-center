# UI Style Audit — v1.6.0

- Resource trend insights panel uses the existing panel, text and button primitives.
- CPU and Memory insight cards share consistent padding, title placement, status placement and baseline alignment.
- Trend direction is communicated by both text and color; color is not the only status indicator.
- The panel uses two columns at 760 logical pixels and above, and one column below that breakpoint.
- Forecast text is explicitly described as a straight-line estimate, not a guarantee.
- Export action is placed in the panel header and appears only when provider samples are available.
- Existing spline chart layout, 1h/24h controls, foreground-only polling and four-panel ordering are preserved.
- Actual Windows DPI and visual QA remain outstanding.
