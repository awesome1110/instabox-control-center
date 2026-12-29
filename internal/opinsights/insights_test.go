package opinsights

import (
	"strings"
	"testing"
	"time"

	"instabox.local/controlcenter/internal/core"
)

func TestAnalyzeOperationStates(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name  string
		op    core.Operation
		cat   string
		attn  bool
		check bool
	}{
		{"success", core.Operation{State: "SUCCEEDED"}, "Completed", false, false},
		{"cooldown", core.Operation{State: "COOLDOWN"}, "Provider cooldown", false, false},
		{"ambiguous", core.Operation{State: "RECONCILIATION_REQUIRED"}, "Outcome uncertain", true, true},
		{"interrupted", core.Operation{State: "INTERRUPTED"}, "Outcome uncertain", true, true},
		{"active", core.Operation{State: "WAITING_FOR_PROVIDER", UpdatedAt: now.Add(-time.Minute)}, "In progress", false, true},
		{"stale active", core.Operation{State: "SUBMITTED", UpdatedAt: now.Add(-6 * time.Minute)}, "Taking longer than expected", true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Analyze(tc.op, now)
			if got.Category != tc.cat || got.NeedsAttention != tc.attn || got.CanCheckStatus != tc.check {
				t.Fatalf("Analyze() = %+v; want category=%q attention=%v check=%v", got, tc.cat, tc.attn, tc.check)
			}
		})
	}
}

func TestClassifyFailureGuidance(t *testing.T) {
	cases := []struct{ message, category, expected string }{
		{"InstaBox API 429 (rate_limited): wait", "Workspace rate limit", "Retry-After"},
		{"InstaBox API 401 (unauthorized)", "Authentication", "API key"},
		{"InstaBox API 403: Required scopes: machines.write", "Permission or scope", "scopes"},
		{"InstaBox API 409 (operation_conflict)", "Existing provider operation", "duplicate"},
		{"InstaBox API 404: not found", "VPS not found", "inventory"},
		{"network/TLS error; request outcome may be unknown", "Network outcome uncertain", "never replay"},
		{"InstaBox API 503: server error", "Provider service error", "ambiguous lifecycle request"},
	}
	for _, tc := range cases {
		got := classifyFailure(strings.ToLower(tc.message))
		if got.Category != tc.category || got.CanCheckStatus || !strings.Contains(strings.ToLower(got.NextStep), strings.ToLower(tc.expected)) {
			t.Errorf("classifyFailure(%q) = %+v", tc.message, got)
		}
	}
}

func TestFailureGuidanceNeverClaimsAutomaticRetry(t *testing.T) {
	for _, msg := range []string{"rate limit", "401 unauthorized", "network/TLS error; request outcome may be unknown", "unknown provider failure"} {
		got := classifyFailure(msg)
		if strings.Contains(strings.ToLower(got.NextStep), "automatically retry") && !strings.Contains(strings.ToLower(got.NextStep), "automatic retries are disabled") {
			t.Fatalf("unsafe retry guidance for %q: %q", msg, got.NextStep)
		}
	}
}
