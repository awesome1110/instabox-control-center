# Product Requirements Roadmap — v1.0.2

The current requirements, including v1.0.1 amendments, are in `PRODUCT_REQUIREMENTS_v1.0.2.md`.

## Milestone roll-up included in v1.0.0

| Milestone | Focus | Final status |
|---|---|---|
| v0.9.2 | Operation recovery, rate limits, backup integrity | Implemented and automated tests pass |
| v0.9.3 | Fleet health, SSH diagnostics, groups/tags/saved views | Implemented and automated tests pass |
| v0.9.4 | Automation pause, dry-run previews, notification rules | Implemented and automated tests pass |
| v0.9.5 | Signed update verification, diagnostics export, security hardening | Implemented; hosting/signing requires product-owner setup |
| v0.9.6 | Responsive UI, high contrast, keyboard navigation, performance hardening | Implemented; visual/resource acceptance requires Windows testing |
| v1.0.0 | Integration, regression coverage and release packaging | Feature-complete release candidate |

## Non-negotiable invariants

1. Only provider-returned VPS instances appear in live inventory.
2. Every workspace uses its own API credentials and account-scoped requests.
3. Live lifecycle writes are disabled at startup and after restore.
4. Uncertain operations are reconciled read-only; non-idempotent POST requests are never blindly replayed.
5. Cooldown/runtime values come from provider responses; missing values are shown as unknown, never guessed.
6. Automation does not bypass provider idle, runtime, quota or cooldown limits.
7. Credentials and private keys are excluded from diagnostics exports and protected in encrypted migration backups.
8. Migration restore is validated and rolls back on failure.
9. A signed update manifest and artifact hash must validate before an update is trusted.
10. Production certification requires live provider acceptance and the 72-hour soak checklist.

## External gates

See `RELEASE_ACCEPTANCE.md`. Live account/API/SSH behavior, Windows GUI behavior, resource budgets, and 72-hour soak cannot be proven by unit tests or cross-compilation.


## v1.0.1 maintenance amendments

- Live lifecycle controls are enabled automatically on every GUI launch and after restore; manual actions remain confirmation-gated.
- Startup recovery never replays interrupted lifecycle operations.
- UI consistency fixes include sidebar focus draw order, neutral initial focus, shared button/panel/status styles, and explicit Workspace Usage states.


## v1.0.2 maintenance amendments

- Standardize explicit icon slots and vertical/horizontal centering against paired text.
- Keep icon font sizing within the available slot height across DPI and compact layouts.
- Preserve all existing VPS workflows and live-write startup behavior.
