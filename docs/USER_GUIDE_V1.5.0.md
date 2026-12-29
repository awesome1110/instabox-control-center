# User Guide — v1.5.0 Fleet Intelligence

## Fleet Intelligence
Open **Fleet Intelligence** from the left navigation. The page summarizes live provider-backed VPS records, workspace state, recent operation outcomes, SSH certificate readiness and tracked runtime. Demo records are excluded.

### Readiness score
Each VPS receives a local 0–100 operational-readiness score. Review the reasons displayed beside each VPS row to understand deductions. Scores are a local operational aid, not an InstaBox uptime SLA. A stale or uncertain VPS must be synchronized before lifecycle actions.

The scoring model starts at 100 and applies visible deductions: disabled workspace −30; rate-limited workspace −12; degraded synchronization −18; stale/uncertain provider state −25; provider-reported failure −35; pending lifecycle operation −4 (or −10 when pending over five minutes); each recent failed/unresolved operation −5 up to −20; incomplete SSH setup −5; expired SSH certificate −20; certificate expiring within two hours −10; active provider cooldown −5. The score is clamped to 0–100. Healthy is 80–100, Attention is 50–79 and Critical is below 50.

### Runtime comparisons
The page compares tracked application runtime over the latest 7 and 30 days with the preceding equal-length period. Runtime comes from recorded sessions and may carry confidence limitations. It is not provider billing.

### Resource alerts
Default thresholds are 85% CPU and 90% memory. Use the minus/plus controls to adjust in five-point increments (50–100%), or disable alerts. An alert requires two consecutive provider samples above threshold. Memory alerts require both used and total memory bytes from the provider.

Resource alert evaluation is restricted to the visible, foreground **VPS Metrics** page for a RUNNING VPS. It uses the existing 30-second monitor. Leaving the page, switching applications, minimizing or hiding to tray pauses sampling and cancels an in-flight request. Paused VPS instances are never woken for metrics.

### Billing and cost
This release does not calculate dollar costs. Use **Workspace Usage** to inspect provider-returned usage fields. No rate card or runtime-to-cost estimate is inferred.

### Export
Select **Export intelligence CSV** to save a summary of readiness scores, runtime comparisons and reasons. The export excludes API credentials, SSH private keys, certificates and credential file paths.
