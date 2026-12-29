// Package intelligence derives explainable fleet readiness and reporting from
// provider-backed application state. It does not infer provider billing or
// fabricate resource samples.
package intelligence

import (
	"encoding/csv"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"instabox.local/controlcenter/internal/core"
	"instabox.local/controlcenter/internal/metricseries"
)

type Alert struct {
	Severity string
	Title    string
	Detail   string
	Machine  string
	Account  string
	At       time.Time
}

type MachineInsight struct {
	ID, Name, Account, State, Band, Confidence string
	Score                                      int
	Reasons                                    []string
	Runtime7d, Previous7d                      time.Duration
	Runtime30d, Previous30d                    time.Duration
	FailedOperations24h                        int
	PendingOperation                           bool
}

type WorkspaceInsight struct {
	ID, Name, Health string
	Machines         int
	Running          int
	Paused           int
	Stale            int
	Pending          int
	Failed24h        int
	Runtime7d        time.Duration
	Previous7d       time.Duration
	RateLimited      bool
	Enabled          bool
}

type Report struct {
	GeneratedAt  time.Time
	OverallScore int
	Healthy      int
	Attention    int
	Critical     int
	Alerts       []Alert
	Machines     []MachineInsight
	Workspaces   []WorkspaceInsight
}

func Analyze(s core.State, now time.Time) Report {
	now = now.UTC()
	r := Report{GeneratedAt: now}
	accounts := make(map[string]core.Account, len(s.Accounts))
	for _, a := range s.Accounts {
		accounts[a.ID] = a
	}
	pending := map[string]core.Operation{}
	failed24 := map[string]int{}
	failedByAccount := map[string]int{}
	workspaceAlerted := map[string]bool{}
	for _, op := range s.Operations {
		if isPending(op.State) {
			if old, ok := pending[op.MachineID]; !ok || op.UpdatedAt.After(old.UpdatedAt) {
				pending[op.MachineID] = op
			}
		}
		if isFailure(op.State) && !op.UpdatedAt.IsZero() && !op.UpdatedAt.Before(now.Add(-24*time.Hour)) && !op.UpdatedAt.After(now.Add(time.Minute)) {
			failed24[op.MachineID]++
			failedByAccount[op.AccountID]++
		}
	}

	var scoreTotal int
	for _, m := range s.Machines {
		if m.Demo {
			continue
		}
		a := accounts[m.Account]
		score := 100
		reasons := make([]string, 0, 8)
		add := func(points int, reason string) {
			score -= points
			reasons = append(reasons, reason)
		}

		if !a.Enabled {
			add(30, "Workspace is disabled")
			if !workspaceAlerted[a.ID] {
				r.Alerts = append(r.Alerts, Alert{Severity: "CRITICAL", Title: "Workspace disabled", Detail: a.Name + " is disabled; provider operations are unavailable.", Account: a.ID, At: now})
				workspaceAlerted[a.ID] = true
			}
		} else if a.RateLimitedUntil.After(now) {
			add(12, "Workspace is rate-limited")
			if !workspaceAlerted[a.ID] {
				r.Alerts = append(r.Alerts, Alert{Severity: "WARNING", Title: "Workspace rate limit active", Detail: a.Name + " is rate-limited until " + a.RateLimitedUntil.Local().Format("15:04 MST") + ".", Account: a.ID, At: now})
				workspaceAlerted[a.ID] = true
			}
		} else if accountDegraded(a) {
			add(18, "Workspace synchronization needs attention")
			if !workspaceAlerted[a.ID] {
				r.Alerts = append(r.Alerts, Alert{Severity: "WARNING", Title: "Workspace synchronization degraded", Detail: a.Name + " needs a successful provider synchronization before its status can be trusted.", Account: a.ID, At: now})
				workspaceAlerted[a.ID] = true
			}
		}

		if core.IsMachineStale(m, now) {
			add(25, "Provider machine state is stale or uncertain")
			severity := "WARNING"
			if m.Uncertain {
				severity = "CRITICAL"
			}
			r.Alerts = append(r.Alerts, Alert{Severity: severity, Title: "VPS state needs verification", Detail: m.Name + " has stale or uncertain provider state. Synchronize before taking lifecycle action.", Machine: m.ID, Account: m.Account, At: now})
		}
		if strings.EqualFold(m.State, "FAILED") || strings.Contains(strings.ToLower(m.Health), "failed") {
			add(35, "Provider reports a failed VPS state")
			r.Alerts = append(r.Alerts, Alert{Severity: "CRITICAL", Title: "VPS reported failed", Detail: m.Name + " · provider state: " + m.State, Machine: m.ID, Account: m.Account, At: now})
		}
		if op, ok := pending[m.ID]; ok {
			age := now.Sub(op.UpdatedAt)
			if age > 5*time.Minute {
				add(10, "Lifecycle operation has been pending for more than five minutes")
				r.Alerts = append(r.Alerts, Alert{Severity: "WARNING", Title: "Lifecycle operation taking longer than expected", Detail: m.Name + " · " + op.Action + " · " + op.State, Machine: m.ID, Account: m.Account, At: op.UpdatedAt})
			} else {
				add(4, "Lifecycle operation is pending")
			}
		}
		if failed24[m.ID] > 0 {
			add(minInt(20, failed24[m.ID]*5), "Recent lifecycle operation failures")
			r.Alerts = append(r.Alerts, Alert{Severity: "WARNING", Title: "Recent lifecycle failures", Detail: fmt.Sprintf("%s has %d failed or unresolved lifecycle operation(s) in the last 24 hours.", m.Name, failed24[m.ID]), Machine: m.ID, Account: m.Account, At: now})
		}
		if m.SSHAlias == "" || m.SSHHost == "" || m.SSHCertificatePath == "" {
			add(5, "SSH connection setup is incomplete")
		}
		if !m.SSHCertificateExpiresAt.IsZero() {
			switch {
			case !m.SSHCertificateExpiresAt.After(now):
				add(20, "SSH certificate has expired")
				r.Alerts = append(r.Alerts, Alert{Severity: "CRITICAL", Title: "SSH certificate expired", Detail: m.Name + " · refresh the certificate before connecting.", Machine: m.ID, Account: m.Account, At: m.SSHCertificateExpiresAt})
			case m.SSHCertificateExpiresAt.Sub(now) <= core.SSHCertificateWarningWindow:
				add(10, "SSH certificate expires within two hours")
				r.Alerts = append(r.Alerts, Alert{Severity: "WARNING", Title: "SSH certificate expiring soon", Detail: m.Name + " · expires " + m.SSHCertificateExpiresAt.Local().Format("15:04 MST") + ".", Machine: m.ID, Account: m.Account, At: m.SSHCertificateExpiresAt})
			}
		}
		if m.CooldownUntil.After(now) {
			add(5, "Provider cooldown currently limits resume eligibility")
		}
		score = clamp(score, 0, 100)
		band := "Healthy"
		if score < 50 {
			band = "Critical"
			r.Critical++
		} else if score < 80 {
			band = "Attention"
			r.Attention++
		} else {
			r.Healthy++
		}
		mReport := MachineInsight{
			ID: m.ID, Name: m.Name, Account: a.Name, State: m.State, Band: band,
			Score: score, Reasons: reasons, Confidence: core.Confidence(m),
			Runtime7d:           core.TotalAt(m, now.Add(-7*24*time.Hour), now, true),
			Previous7d:          core.TotalAt(m, now.Add(-14*24*time.Hour), now.Add(-7*24*time.Hour), false),
			Runtime30d:          core.TotalAt(m, now.Add(-30*24*time.Hour), now, true),
			Previous30d:         core.TotalAt(m, now.Add(-60*24*time.Hour), now.Add(-30*24*time.Hour), false),
			FailedOperations24h: failed24[m.ID], PendingOperation: func() bool { _, ok := pending[m.ID]; return ok }(),
		}
		r.Machines = append(r.Machines, mReport)
		scoreTotal += score
	}
	if len(r.Machines) > 0 {
		r.OverallScore = scoreTotal / len(r.Machines)
	}

	for _, a := range s.Accounts {
		w := WorkspaceInsight{ID: a.ID, Name: a.Name, Health: healthLabel(a, now), Enabled: a.Enabled, RateLimited: a.RateLimitedUntil.After(now), Failed24h: failedByAccount[a.ID]}
		for _, m := range s.Machines {
			if m.Demo || m.Account != a.ID {
				continue
			}
			w.Machines++
			if m.State == "RUNNING" {
				w.Running++
			}
			if m.State == "PAUSED" {
				w.Paused++
			}
			if core.IsMachineStale(m, now) {
				w.Stale++
			}
			if _, ok := pending[m.ID]; ok {
				w.Pending++
			}
			w.Runtime7d += core.TotalAt(m, now.Add(-7*24*time.Hour), now, true)
			w.Previous7d += core.TotalAt(m, now.Add(-14*24*time.Hour), now.Add(-7*24*time.Hour), false)
		}
		r.Workspaces = append(r.Workspaces, w)
	}

	sort.SliceStable(r.Machines, func(i, j int) bool {
		if r.Machines[i].Score != r.Machines[j].Score {
			return r.Machines[i].Score < r.Machines[j].Score
		}
		return strings.ToLower(r.Machines[i].Name) < strings.ToLower(r.Machines[j].Name)
	})
	sort.SliceStable(r.Workspaces, func(i, j int) bool {
		left := r.Workspaces[i].Stale + r.Workspaces[i].Pending + r.Workspaces[i].Failed24h
		right := r.Workspaces[j].Stale + r.Workspaces[j].Pending + r.Workspaces[j].Failed24h
		if left != right {
			return left > right
		}
		return strings.ToLower(r.Workspaces[i].Name) < strings.ToLower(r.Workspaces[j].Name)
	})
	sort.SliceStable(r.Alerts, func(i, j int) bool {
		rank := func(v string) int {
			switch v {
			case "CRITICAL":
				return 0
			case "WARNING":
				return 1
			default:
				return 2
			}
		}
		if rank(r.Alerts[i].Severity) != rank(r.Alerts[j].Severity) {
			return rank(r.Alerts[i].Severity) < rank(r.Alerts[j].Severity)
		}
		return r.Alerts[i].At.After(r.Alerts[j].At)
	})
	return r
}

func ResourceLevels(samples []metricseries.Sample) map[string]float64 {
	levels := map[string]float64{}
	if len(samples) == 0 {
		return levels
	}
	last := samples[len(samples)-1]
	if last.CPUUsedPct != nil && *last.CPUUsedPct >= 0 && *last.CPUUsedPct <= 100 {
		levels["CPU"] = *last.CPUUsedPct
	}
	if last.MemUsedBytes != nil && last.MemTotalBytes != nil && *last.MemTotalBytes > 0 && *last.MemUsedBytes >= 0 {
		pct := *last.MemUsedBytes / *last.MemTotalBytes * 100
		if pct >= 0 && pct <= 100 {
			levels["Memory"] = pct
		}
	}
	return levels
}

type ResourceAlert struct {
	Resource                 string
	CurrentPct, ThresholdPct float64
}

// EvaluateResourceAlerts requires two adjacent provider samples over the
// configured threshold. It is pure; callers must enforce foreground-only
// polling before invoking it.
func EvaluateResourceAlerts(samples []metricseries.Sample, settings core.IntelligenceSettings) []ResourceAlert {
	if !settings.ResourceAlertsEnabled || len(samples) < 2 {
		return nil
	}
	out := make([]ResourceAlert, 0, 2)
	prev, last := samples[len(samples)-2], samples[len(samples)-1]
	if settings.CPUWarningPct > 0 && prev.CPUUsedPct != nil && last.CPUUsedPct != nil &&
		*prev.CPUUsedPct >= float64(settings.CPUWarningPct) && *last.CPUUsedPct >= float64(settings.CPUWarningPct) &&
		*prev.CPUUsedPct <= 100 && *last.CPUUsedPct <= 100 {
		out = append(out, ResourceAlert{Resource: "CPU", CurrentPct: *last.CPUUsedPct, ThresholdPct: float64(settings.CPUWarningPct)})
	}
	memoryPct := func(s metricseries.Sample) (float64, bool) {
		if s.MemUsedBytes == nil || s.MemTotalBytes == nil || *s.MemTotalBytes <= 0 || *s.MemUsedBytes < 0 {
			return 0, false
		}
		v := *s.MemUsedBytes / *s.MemTotalBytes * 100
		return v, v >= 0 && v <= 100
	}
	prevMem, prevOK := memoryPct(prev)
	lastMem, lastOK := memoryPct(last)
	if settings.MemoryWarningPct > 0 && prevOK && lastOK && prevMem >= float64(settings.MemoryWarningPct) && lastMem >= float64(settings.MemoryWarningPct) {
		out = append(out, ResourceAlert{Resource: "Memory", CurrentPct: lastMem, ThresholdPct: float64(settings.MemoryWarningPct)})
	}
	return out
}

func WriteCSV(w io.Writer, report Report) error {
	cw := csv.NewWriter(w)
	if err := cw.Write([]string{"generated_at_utc", "machine", "workspace", "state", "readiness_score", "readiness_band", "runtime_7d", "previous_7d", "runtime_30d", "previous_30d", "failed_operations_24h", "runtime_confidence", "reasons"}); err != nil {
		return err
	}
	for _, m := range report.Machines {
		row := []string{report.GeneratedAt.Format(time.RFC3339), m.Name, m.Account, m.State, fmt.Sprint(m.Score), m.Band,
			m.Runtime7d.Round(time.Second).String(), m.Previous7d.Round(time.Second).String(), m.Runtime30d.Round(time.Second).String(), m.Previous30d.Round(time.Second).String(),
			fmt.Sprint(m.FailedOperations24h), m.Confidence, strings.Join(m.Reasons, "; ")}
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

func isPending(state string) bool {
	switch strings.ToUpper(state) {
	case "QUEUED", "VALIDATING", "SUBMITTING", "SUBMITTED", "WAITING_FOR_PROVIDER", "VERIFYING", "RECONCILING", "INTERRUPTED", "RECONCILIATION_REQUIRED", "TIMED_OUT":
		return true
	default:
		return false
	}
}
func isFailure(state string) bool {
	switch strings.ToUpper(state) {
	case "FAILED", "TIMED_OUT", "RECONCILIATION_REQUIRED", "INTERRUPTED":
		return true
	default:
		return false
	}
}
func accountDegraded(a core.Account) bool {
	h := strings.ToLower(a.Health)
	return a.LastSync.IsZero() || strings.Contains(h, "unavailable") || strings.Contains(h, "failed") || strings.Contains(h, "reconnect") || strings.Contains(h, "degraded")
}
func healthLabel(a core.Account, now time.Time) string {
	if !a.Enabled {
		return "Disabled"
	}
	if a.RateLimitedUntil.After(now) {
		return "Rate limited"
	}
	if accountDegraded(a) {
		return "Needs synchronization"
	}
	return "Connected"
}

func clamp(v, low, high int) int {
	if v < low {
		return low
	}
	if v > high {
		return high
	}
	return v
}
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
