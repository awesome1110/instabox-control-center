// Package opinsights turns persisted lifecycle operation records into concise,
// read-only recovery guidance. It never retries or mutates provider operations.
package opinsights

import (
	"strings"
	"time"

	"instabox.local/controlcenter/internal/core"
)

type Insight struct {
	Category       string
	Severity       string // SUCCESS, INFO, WARNING, ERROR
	Summary        string
	NextStep       string
	NeedsAttention bool
	CanCheckStatus bool
}

func Analyze(op core.Operation, now time.Time) Insight {
	state := strings.ToUpper(strings.TrimSpace(op.State))
	errText := strings.ToLower(strings.TrimSpace(op.Error))
	updated := op.UpdatedAt
	if updated.IsZero() {
		updated = op.CreatedAt
	}
	age := time.Duration(0)
	if !updated.IsZero() && !now.IsZero() && now.After(updated) {
		age = now.Sub(updated)
	}

	switch state {
	case "SUCCEEDED":
		return Insight{"Completed", "SUCCESS", "The provider operation completed and the final state was verified.", "No action is needed.", false, false}
	case "COOLDOWN":
		return Insight{"Provider cooldown", "WARNING", "InstaBox rejected the resume because the provider cooldown is active.", "Wait until the provider-reported cooldown expiry, then refresh the VPS state before starting a separate resume action.", false, false}
	case "RECONCILIATION_REQUIRED", "INTERRUPTED", "TIMED_OUT":
		return Insight{"Outcome uncertain", "ERROR", "The operation outcome has not been conclusively verified.", "Use Check status for read-only provider reconciliation. Do not submit another Pause/Resume request for this operation.", true, true}
	case "FAILED":
		return classifyFailure(errText)
	case "QUEUED", "VALIDATING", "SUBMITTING", "SUBMITTED", "WAITING_FOR_PROVIDER", "VERIFYING", "RECONCILING":
		if age >= 5*time.Minute {
			return Insight{"Taking longer than expected", "WARNING", "The provider operation has remained active for at least five minutes.", "Use Check status to read the existing provider operation. No new lifecycle request is required.", true, true}
		}
		return Insight{"In progress", "INFO", "The provider operation is still being processed.", "Wait for the provider result. If it remains pending, check its status; do not create a duplicate action.", false, true}
	default:
		if errText != "" {
			return classifyFailure(errText)
		}
		return Insight{"Unclassified state", "WARNING", "The operation has an unrecognized state and needs review.", "Refresh provider state and inspect the operation before taking another action.", true, false}
	}
}

func classifyFailure(message string) Insight {
	switch {
	case strings.Contains(message, "machine_cooldown") || strings.Contains(message, "cooldown"):
		return Insight{"Provider cooldown", "WARNING", "The provider reports that this VPS is still in cooldown.", "Wait for the provider-supplied cooldown expiry. Refresh the VPS state before starting a separate resume action.", true, false}
	case strings.Contains(message, "429") || strings.Contains(message, "rate limit") || strings.Contains(message, "rate_limited") || strings.Contains(message, "retry-after"):
		return Insight{"Workspace rate limit", "WARNING", "InstaBox is temporarily limiting requests for this workspace.", "Wait for the provider Retry-After window to expire. Avoid repeated requests; other workspaces may remain available.", true, false}
	case strings.Contains(message, "401") || strings.Contains(message, "unauthorized") || strings.Contains(message, "invalid api key") || strings.Contains(message, "credential"):
		return Insight{"Authentication", "ERROR", "The workspace could not authenticate this request.", "Reconnect the affected workspace or replace its API key. Never paste credentials into diagnostics or support messages.", true, false}
	case strings.Contains(message, "403") || strings.Contains(message, "forbidden") || strings.Contains(message, "required scopes") || strings.Contains(message, "permission"):
		return Insight{"Permission or scope", "ERROR", "The workspace authenticated, but the requested action may not be permitted.", "Review the API key's required scopes and workspace permissions before trying a separate action.", true, false}
	case strings.Contains(message, "409") || strings.Contains(message, "operation_conflict") || strings.Contains(message, "conflict"):
		return Insight{"Existing provider operation", "WARNING", "InstaBox reports an existing or conflicting operation.", "Check the existing provider operation and final VPS state. Do not submit a duplicate lifecycle request.", true, false}
	case strings.Contains(message, "404") || strings.Contains(message, "not found"):
		return Insight{"VPS not found", "ERROR", "The provider could not find the requested VPS or resource.", "Refresh the affected workspace inventory and verify that the VPS still exists before taking another action.", true, false}
	case strings.Contains(message, "400") || strings.Contains(message, "422") || strings.Contains(message, "validation") || strings.Contains(message, "invalid request"):
		return Insight{"Request rejected", "WARNING", "The provider rejected the request as invalid or ineligible.", "Review the provider message and VPS prerequisites. Correct the cause before starting a separate action.", true, false}
	case strings.Contains(message, "outcome may be unknown") || strings.Contains(message, "network/tls") || strings.Contains(message, "connection reset") || strings.Contains(message, "unexpected eof") || strings.Contains(message, "context deadline exceeded") || strings.Contains(message, "i/o timeout"):
		return Insight{"Network outcome uncertain", "ERROR", "The connection failed and the submission outcome may be unknown.", "Review the provider state before starting a separate action. Never replay an ambiguous Pause/Resume request.", true, false}
	case strings.Contains(message, "500") || strings.Contains(message, "502") || strings.Contains(message, "503") || strings.Contains(message, "504") || strings.Contains(message, "server error"):
		return Insight{"Provider service error", "WARNING", "InstaBox returned a server-side error.", "Wait briefly, refresh provider state and inspect the operation. Do not automatically repeat an ambiguous lifecycle request.", true, false}
	default:
		return Insight{"Provider or local failure", "WARNING", "The operation failed; the saved error needs review.", "Review the provider message and current VPS state before starting a separate action. Automatic retries are disabled.", true, false}
	}
}
