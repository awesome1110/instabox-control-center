# UI Style Audit — v2.1.1 Remote Desktop Viewer

- The viewer opens in a standard resizable browser app window; it is no longer forced into OS-level full-screen mode at launch.
- The toolbar has a single state-aware display-mode control: **Enter full screen** / **Switch to windowed mode**.
- Full-screen state is synchronized through the browser `fullscreenchange` event.
- The toolbar remains available in browser full-screen so the user can return to the same window without disconnecting.
- The iframe is not reloaded when changing display mode; reconnect and link renewal remain separate controls.
- The toolbar uses consistent 44 px windowed and 42 px full-screen heights, keyboard focus styling, and a compact layout on narrow windows.
- Window resizing uses the browser's responsive iframe viewport; provider desktop resolution remains the selected server-side dimension.
- Actual Windows Edge/Chrome app-mode and DPI testing remains an external acceptance item.
