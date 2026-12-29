# Product Requirements — v1.5.0 Fleet Intelligence

This addendum extends v1.4.0 and preserves every earlier requirement and operational safeguard.

## 1. Explainable operational readiness
- Add a Fleet Intelligence page for provider-backed, non-demo VPS instances and connected workspaces.
- Each VPS receives a 0–100 local operational-readiness score. The page must expose the reasons for each deduction. The score is not a provider SLA, uptime guarantee or billing value.
- Score inputs are limited to current app state: workspace availability/rate limits, stale or uncertain provider state, provider failure state, pending lifecycle operations, recent failed/unresolved operations, SSH setup/certificate readiness and active provider cooldown.
- Demo/synthetic VPS records are excluded. Missing provider data is never replaced with invented values.

## 2. Smart findings
- Identify disabled, rate-limited or degraded workspaces; stale/uncertain VPS state; provider-reported failed states; long-pending lifecycle operations; recent failed/unresolved operations; and expired/expiring SSH certificates.
- Findings must be actionable and must not submit lifecycle actions automatically.
- Do not expose API keys, private keys, SSH certificates, credential paths or raw provider error payloads in reports.

## 3. Resource usage alerts
- Persist a resource-alert enable switch and CPU/memory percentage thresholds. Defaults are CPU 85% and memory 90%; valid configurable range is 50–100%, adjusted in 5-point increments.
- Trigger only after two consecutive provider samples exceed a configured threshold. CPU must be a provider-reported percentage. Memory percentage requires both provider-reported used and total bytes. Do not infer missing totals, disk I/O or network samples.
- Evaluate alerts only while VPS Metrics is the active visible foreground page, the selected VPS is provider-backed and RUNNING, and the existing metrics monitor is actively polling.
- Keep the existing 30-second polling interval, 1h/24h history, cancellation on page/focus/minimize/tray changes, and no-wake behavior. Do not add background metrics polling.
- Notifications must respect the application notification setting and quiet hours. Alert episodes should not repeatedly notify until the measured value falls below threshold and later crosses again.

## 4. Runtime and performance comparisons
- Compare current and preceding 7-day and 30-day runtime using the existing recorded session history and runtime confidence semantics.
- Workspace reporting includes VPS counts, running/paused counts, stale and pending counts, recent failures, and tracked runtime.
- Runtime is application-tracked, not provider billing. Do not convert runtime to dollars or infer prices. Provider-reported billing amounts, if any, remain in Workspace Usage.
- CPU/memory historical charts remain provider-supplied in the foreground-only VPS Metrics page; Fleet Intelligence must not create synthetic time-series history.

## 5. Export
- Add a CSV export with generation time, machine/workspace names, state, readiness score/band, tracked runtime comparisons, recent failure count, runtime confidence and score reasons.
- Exclude API credentials, private keys, certificates, local credential file paths and raw provider payloads.

## 6. Migration and compatibility
- Older state files without intelligence settings migrate to enabled resource alerts with CPU 85% and memory 90%.
- Settings are persisted through the existing state store and included automatically in encrypted migration backups through the existing State snapshot.
- Preserve all v1.4.0 schedules, task history, automation pause state, accounts, VPS records, SSH settings, metrics behavior, themes, startup settings and update verification.

## 7. Release exit criteria
- Unit tests cover readiness scoring/reasons, stale and uncertain state, failed/pending operations, runtime period intersections, workspace summaries, resource alert threshold crossing, missing memory totals, demo exclusion, settings migration/persistence and CSV privacy.
- `go test ./...` and `go vet -unsafeptr=false ./...` pass.
- Windows x64 GUI build, Windows x64 core test-binary cross-compilation, PE AMD64 verification and SHA-256 sidecar verification pass.
- Windows visual/DPI/keyboard testing, live provider metrics alert behavior, encrypted backup restore and 72-hour stability remain external gates.
