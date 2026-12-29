# InstaBox Control Center — Product Requirements Addendum v1.2.0

**Baseline:** v1.1.0 source package  
**Release scope:** SSH connection center, local readiness checks and real SSH handshake verification  
**Target:** Windows 11 x64, Go 1.23+, native Win32/GDI, CGO disabled

This addendum extends `PRODUCT_REQUIREMENTS_v1.1.0.md` and the prior full requirements. Existing account, lifecycle, runtime, cooldown, automation, backup and update safeguards remain in force.

## 1. Goals

1. Provide one place to inspect SSH setup and connect to provider-backed VPS instances.
2. Distinguish an alias being configured from local credential files being present and a real SSH handshake being verified.
3. Make certificate/key problems actionable without reading or exposing private-key contents.
4. Keep SSH tests user-initiated, bounded, non-interactive and non-mutating.
5. Refine the dashboard based on the user's v1.1.0 Windows screenshot.

## 2. SSH connection center

### REQ-SSH-CENTER-001 — Provider-backed inventory (P1)
- Show only real provider-returned machines; exclude demo records.
- Show machine name, alias, workspace and a local credential readiness status.
- Support search by VPS name, alias and workspace.
- Support filters for all machines, configured aliases, missing setup, credential issues and tracked certificates whose recorded expiry is more than 24 hours away.
- Support pagination when the list exceeds the visible row count.

### REQ-SSH-CENTER-002 — Local credential readiness (P1)
- Check whether the recorded private-key and certificate files exist using file metadata only.
- Classify missing alias, untracked key, missing key file, missing certificate file, unknown expiry, expired certificate, expiring-within-24-hours certificate and tracked certificate with expiry more than 24 hours away.
- Never read private-key file contents for display, diagnostics or readiness checks.
- Do not label a configured alias as a verified connection. Only a successful handshake test may be described as handshake verified.

### REQ-SSH-CENTER-003 — Non-interactive handshake test (P1)
- Provide a user-initiated test for the selected alias.
- Use the user's OpenSSH config and respect the configured host-key verification policy.
- Use `BatchMode=yes`, one connection attempt, a bounded connect timeout, `ControlMaster=no`, `ControlPath=none` and no pseudo-terminal.
- Send no remote command and close standard input immediately so the non-interactive session exits after authentication.
- Apply an overall timeout and return a bounded, human-readable result with duration and checked time.
- Do not issue InstaBox pause/resume or other lifecycle API calls.
- Do not automatically retry a failed connection.
- A host-key mismatch or unknown host key must remain a failure requiring user review; do not weaken host-key checks automatically.

### REQ-SSH-CENTER-004 — Connection actions (P1)
- Provide direct navigation to alias management and detailed local diagnostics.
- Provide explicit certificate refresh and one-terminal launch actions.
- Certificate refresh is a single user-requested provider API call and must not run in a loop.
- Terminal launch is a single process start; the app must not repeatedly reopen terminals.

## 3. Dashboard and visual refinements

### REQ-UI-012 — Overview clarity (P2)
- The Recent operations navigation button must not truncate at the normal desktop width; use a concise label at narrower widths.
- Show a footer scroll hint when Overview content extends below the viewport.
- Route SSH setup attention to the SSH connection center.
- Preserve the current dashboard hierarchy, typography, theme palette and icon alignment.

### REQ-UI-013 — Responsive SSH center (P1)
- Summary cards, search, filters and actions must reflow on narrow windows.
- All actions must remain keyboard reachable and off-screen controls must not receive clicks.
- Keep status text and icon alignment consistent with the shared Win32/GDI UI system.

## 4. Existing behavior that must remain unchanged

- Account-scoped API credentials and workspace isolation.
- Provider-only inventory and provider-authoritative VPS state/cooldown.
- Live lifecycle authorization on interactive GUI startup; startup itself submits no lifecycle writes.
- Manual pause/resume confirmation and fresh-state checks.
- Read-only reconciliation of interrupted/uncertain operations; never blindly replay lifecycle POST requests.
- One-shot user-armed SSH reconnect after provider-confirmed cooldown; no automatic resume or reconnect loop.
- Existing SSH alias ownership markers, user SSH config preservation and host CA trust handling.
- Encrypted migration backup/restore, credential protection, startup, schedules, notifications, themes and signed update verification.

## 5. Release verification

Automated checks: `go test ./...`, `go vet -unsafeptr=false ./...`, Windows x64 GUI build, Windows core test-binary cross-compilation, PE AMD64 verification and SHA-256 sidecar verification.

External acceptance: Windows 11 visual/DPI testing at 100%, 125%, 150% and 200%; keyboard-only navigation; real provider SSH certificate issuance/refresh; successful handshake; expired certificate; missing key/certificate; host-key mismatch; gateway unreachable; wrong identity; terminal launch; encrypted backup/restore on a clean profile; and the 72-hour soak.

## 6. Definition of done

The source milestone is complete when the SSH connection center and handshake test are implemented, automated checks and static analysis pass, the Windows x64 executable and checksum are verified, and outstanding external acceptance requirements are documented. Production certification remains blocked until Windows and live-provider gates are recorded.
