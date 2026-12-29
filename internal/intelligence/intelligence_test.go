package intelligence

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"instabox.local/controlcenter/internal/core"
	"instabox.local/controlcenter/internal/metricseries"
)

func ptr(v float64) *float64 { return &v }

func TestAnalyzeProducesExplainableScoresAndRuntimeComparison(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	s := core.State{
		Accounts: []core.Account{{ID: "acct", Name: "Production", Enabled: true, Health: "Connected", LastSync: now}},
		Machines: []core.Machine{
			{ID: "acct/healthy", Account: "acct", Name: "healthy", State: "RUNNING", Seen: now, Sessions: []core.Session{{Start: now.Add(-3 * 24 * time.Hour), End: now, Confidence: "PROVIDER_EXACT"}}, SSHAlias: "healthy", SSHHost: "ssh.example", SSHCertificatePath: "cert", SSHCertificateExpiresAt: now.Add(24 * time.Hour)},
			{ID: "acct/stale", Account: "acct", Name: "stale", State: "PAUSED", Seen: now.Add(-time.Hour), Uncertain: true},
		},
		Operations: []core.Operation{{ID: "op", AccountID: "acct", MachineID: "acct/stale", Action: "Resume", State: "FAILED", UpdatedAt: now.Add(-time.Hour)}},
	}
	r := Analyze(s, now)
	if r.OverallScore <= 0 || len(r.Machines) != 2 || r.Machines[0].Name != "stale" {
		t.Fatalf("unexpected report: %+v", r)
	}
	if r.Machines[0].Score >= r.Machines[1].Score || r.Machines[0].FailedOperations24h != 1 {
		t.Fatalf("stale/failed machine should rank below healthy machine: %+v", r.Machines)
	}
	if r.Machines[1].Runtime7d <= 0 || r.Machines[1].Previous7d != 0 {
		t.Fatalf("runtime comparison not computed from recorded sessions: %+v", r.Machines[1])
	}
	if len(r.Alerts) == 0 || r.Workspaces[0].Failed24h != 1 {
		t.Fatalf("expected failure alerts and workspace summary: %+v", r)
	}
}

func TestAnalyzeExcludesDemoAndDoesNotInventBilling(t *testing.T) {
	s := core.State{Machines: []core.Machine{{ID: "demo/m", Name: "demo", Demo: true}}}
	r := Analyze(s, time.Now())
	if len(r.Machines) != 0 || r.OverallScore != 0 {
		t.Fatalf("demo records must not enter live intelligence: %+v", r)
	}
}

func TestResourceAlertsRequireTwoConsecutiveProviderSamples(t *testing.T) {
	settings := core.DefaultIntelligenceSettings()
	samples := []metricseries.Sample{
		{CPUUsedPct: ptr(91), MemUsedBytes: ptr(95), MemTotalBytes: ptr(100)},
	}
	if got := EvaluateResourceAlerts(samples, settings); len(got) != 0 {
		t.Fatalf("one sample must not trigger a resource alert: %+v", got)
	}
	samples = append(samples, metricseries.Sample{CPUUsedPct: ptr(92), MemUsedBytes: ptr(96), MemTotalBytes: ptr(100)})
	got := EvaluateResourceAlerts(samples, settings)
	if len(got) != 2 || got[0].Resource != "CPU" || got[1].Resource != "Memory" {
		t.Fatalf("two high samples should trigger CPU and memory alerts: %+v", got)
	}
	settings.ResourceAlertsEnabled = false
	if got := EvaluateResourceAlerts(samples, settings); len(got) != 0 {
		t.Fatalf("disabled resource alerts should not trigger: %+v", got)
	}
}

func TestResourceAlertsDoNotInferMissingMemoryTotal(t *testing.T) {
	settings := core.DefaultIntelligenceSettings()
	samples := []metricseries.Sample{{MemUsedBytes: ptr(95)}, {MemUsedBytes: ptr(96)}}
	if got := EvaluateResourceAlerts(samples, settings); len(got) != 0 {
		t.Fatalf("missing memory total must not be inferred: %+v", got)
	}
}

func TestWriteCSVExportsOnlyOperationalSummary(t *testing.T) {
	r := Analyze(core.State{Machines: []core.Machine{{ID: "acct/m", Account: "acct", Name: "api", State: "STOPPED", Seen: time.Now(), SSHPrivateKeyPath: "private-key-path"}}}, time.Now())
	var b bytes.Buffer
	if err := WriteCSV(&b, r); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "readiness_score") || strings.Contains(b.String(), "private-key-path") {
		t.Fatalf("CSV missing summary or leaked a private-key path: %s", b.String())
	}
}
