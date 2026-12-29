# Implementation Status — v2.1.1

## Implemented
- More tolerant, bounded parser for InstaBox desktop stream response envelopes and URL/expiry field aliases.
- Supports RFC3339 timestamps, Unix seconds, Unix milliseconds, and explicit relative expiry fields.
- Accepts HTTPS stream URLs with fragments; continues to reject HTTP, missing hosts, URL user-info, missing expiry and expired links.
- Replaces generic stream validation failures with specific messages that do not disclose bearer URLs.
- Edge/Chrome app-mode viewer now opens windowed and resizable by default; removed forced `--start-fullscreen` launch flag.
- Viewer toolbar toggles between windowed and Fullscreen API modes without changing the iframe URL or provider session.
- Full-screen state updates the toggle label; Escape/F11/Alt+Enter are handled when the wrapper receives keyboard input.
- Main application action renamed to **Open desktop viewer**.

## Validation
- Full `go test ./...`: PASS.
- `go vet -unsafeptrptr=false ./...`: PASS.
- Targeted `go test -race ./internal/core ./internal/desktopviewer`: PASS.
- Windows x64 GUI cross-build: PASS.
- Windows x64 test-binary cross-compilation: PASS.
- Windows x64 vet: PASS.
- PE32+/AMD64 and SHA-256 verification: PASS.

## External acceptance still required
- Live InstaBox stream creation using the user's actual workspace and VPS.
- Windows 11 Edge/Chrome app-window and Fullscreen API transition testing.
- Browser iframe behavior and keyboard input testing at common DPI settings.
- Real SSH certificate renewal near expiry, encrypted migration restore and 72-hour stability soak.
