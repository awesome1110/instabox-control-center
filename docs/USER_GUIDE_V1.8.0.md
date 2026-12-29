# User Guide — v1.8.0 Operation Recovery & Provider Diagnostics

## Operation Queue
Open **Operation queue** from the sidebar. The top filters show counts for all operations, operations needing review, active operations, failures and completed operations. Counts are calculated from the locally saved operation list.

Use the search box to find an operation by VPS name, action, state, provider error or suggested next step. Search is local and does not send the text to InstaBox. Press **Ctrl+F** while on the Operation Queue page to focus this search.

Each operation card displays its current state, a short explanation, a suggested next step, the provider operation reference and its last update time. Active operations that remain pending for five minutes or longer are highlighted for review.

## Safe recovery
- **Check status** performs read-only reconciliation of the existing provider operation. It does not submit a new Pause/Resume request.
- **Close as not applied** is available only for eligible ambiguous operations without a provider operation ID. It requires confirmation and a fresh provider machine read.
- Terminal failures do not display a Check status action when the engine does not permit reconciliation for that state. Review the suggested next step, refresh provider inventory if needed and verify the current VPS state before creating a separate action.
- Rate-limit and cooldown guidance never invents an expiry time. Follow the provider-supplied Retry-After or cooldown information shown elsewhere in the application.

## Important safeguards
Operation insights are local guidance based on saved operation state and error text. They are not a live provider health check. The feature adds no background polling and never retries or replays lifecycle requests. All existing manual confirmation, workspace isolation, cooldown, automation, SSH certificate, backup and metrics-monitoring safeguards remain in force.
