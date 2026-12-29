# Product Requirements — v2.1.1 Remote Desktop Fixes

## Goals
- Correctly handle valid InstaBox desktop stream responses without weakening HTTPS or expiry validation.
- Make the remote desktop viewer start in a normal resizable window.
- Let users switch between windowed and full-screen modes without disconnecting the desktop.

## Requirements
1. Parse the documented `{url, expiresAt}` response and common envelope variants (`data`, `stream`, `result`, `desktop`, `session`).
2. Support camelCase and snake_case URL/expiry fields, RFC3339 timestamps, Unix seconds/milliseconds and explicit relative expiry fields.
3. Reject malformed URLs, non-HTTPS schemes, missing hostnames, embedded user-info, missing expiry and expired links.
4. Do not include bearer URLs in diagnostics or errors.
5. Open Edge/Chrome app mode in a resizable window; do not force browser full-screen at launch.
6. Provide an in-viewer toggle for windowed and full-screen display modes.
7. Keep the iframe and provider session intact when toggling display modes.
8. Preserve explicit close/revoke behavior and all VPS lifecycle safeguards.

## Out of scope
- Installing another VNC server.
- Exposing a public VNC port.
- Automatically resuming a paused VPS.
- Using undocumented InstaBox desktop resize or stop endpoints.
