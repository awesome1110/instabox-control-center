package diagnostics

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"instabox.local/controlcenter/internal/core"
)

var (
	pemBlock      = regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]+-----.*?-----END [A-Z0-9 ]+-----`)
	bearer        = regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9._~+/-]+=*`)
	secretKV      = regexp.MustCompile(`(?i)(api[_-]?key|access[_-]?token|refresh[_-]?token|authorization|password|passphrase|private[_-]?key|client[_-]?secret|aws_secret_access_key|secret[_-]?key|secret)\s*[:=]\s*(?:"[^"]*"|'[^']*'|[^\s,;]+)`)
	urlQuery      = regexp.MustCompile(`(?i)(https?://[^\s?]+)\?[^\s]+`)
	urlUserInfo   = regexp.MustCompile(`(?i)(https?://)[^/@\s:]+:[^/@\s]+@`)
	emailAddress  = regexp.MustCompile(`(?i)\b[A-Z0-9._%+\-]+@[A-Z0-9.\-]+\.[A-Z]{2,}\b`)
	jwtToken      = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\b`)
	githubToken   = regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,})\b`)
	slackToken    = regexp.MustCompile(`\bxox[baprs]-[A-Za-z0-9-]{10,}\b`)
	awsAccessKey  = regexp.MustCompile(`\b(?:AKIA|ASIA)[A-Z0-9]{16}\b`)
	genericSecret = regexp.MustCompile(`\b(?:sk|rk)-[A-Za-z0-9_-]{20,}\b`)
)

func Redact(input string) string {
	v := strings.ReplaceAll(input, "\x00", "")
	v = pemBlock.ReplaceAllString(v, "[REDACTED PEM MATERIAL]")
	v = bearer.ReplaceAllString(v, "Bearer [REDACTED]")
	v = secretKV.ReplaceAllString(v, "$1=[REDACTED]")
	v = urlUserInfo.ReplaceAllString(v, "$1[REDACTED]@")
	v = urlQuery.ReplaceAllString(v, "$1?[REDACTED QUERY]")
	v = jwtToken.ReplaceAllString(v, "[REDACTED JWT]")
	v = githubToken.ReplaceAllString(v, "[REDACTED GITHUB TOKEN]")
	v = slackToken.ReplaceAllString(v, "[REDACTED SLACK TOKEN]")
	v = awsAccessKey.ReplaceAllString(v, "[REDACTED AWS KEY]")
	v = genericSecret.ReplaceAllString(v, "[REDACTED SECRET TOKEN]")
	v = emailAddress.ReplaceAllString(v, "[REDACTED EMAIL]")
	runes := []rune(v)
	if len(runes) > 2048 {
		v = string(runes[:2048]) + "…[TRUNCATED]"
	}
	return v
}

func fingerprint(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:8])
}

type Account struct {
	Label, Reference, Health   string
	Enabled                    bool
	LastSync, RateLimitedUntil time.Time
}

type Machine struct {
	Reference, Workspace, State, Health      string
	Uncertain, CooldownActive, SSHConfigured bool
	LastSeen, CooldownUntil                  time.Time
}

type Operation struct {
	ID, Workspace, MachineReference, Action, State, ProviderOperationID, Error string
	CreatedAt, UpdatedAt                                                       time.Time
}

type Bundle struct {
	Format             string                                                          `json:"format"`
	GeneratedAt        time.Time                                                       `json:"generatedAt"`
	ApplicationVersion string                                                          `json:"applicationVersion"`
	Runtime            struct{ GoVersion, OS, Architecture string }                    `json:"runtime"`
	Counts             struct{ Accounts, Machines, Operations, Schedules, Events int } `json:"counts"`
	Accounts           []Account                                                       `json:"accounts"`
	Machines           []Machine                                                       `json:"machines"`
	Operations         []Operation                                                     `json:"operations"`
	RecentEvents       []core.Event                                                    `json:"recentEvents"`
}

func Build(state core.State, now time.Time, version string) ([]byte, error) {
	b := Bundle{Format: "instabox-control-center-diagnostics-v2", GeneratedAt: now.UTC(), ApplicationVersion: version}
	b.Runtime.GoVersion, b.Runtime.OS, b.Runtime.Architecture = runtime.Version(), runtime.GOOS, runtime.GOARCH
	b.Counts.Accounts, b.Counts.Machines, b.Counts.Operations, b.Counts.Schedules, b.Counts.Events = len(state.Accounts), len(state.Machines), len(state.Operations), len(state.Tasks), len(state.Events)
	machineLabels := make(map[string]string, len(state.Machines))
	for i, a := range state.Accounts {
		label := "Workspace " + strconv.Itoa(i+1)
		if a.ID != "" {
			label += " · " + fingerprint(a.ID)
		}
		b.Accounts = append(b.Accounts, Account{Label: label, Reference: fingerprint(a.ID), Health: Redact(a.Health), Enabled: a.Enabled, LastSync: a.LastSync, RateLimitedUntil: a.RateLimitedUntil})
	}
	for _, m := range state.Machines {
		if m.Demo {
			continue
		}
		ref := fingerprint(m.ID)
		if m.Name != "" {
			machineLabels[m.Name] = "Machine " + ref
		}
		b.Machines = append(b.Machines, Machine{Reference: ref, Workspace: fingerprint(m.Account), State: Redact(m.State), Health: Redact(m.Health), Uncertain: m.Uncertain, CooldownActive: m.CooldownUntil.After(now), CooldownUntil: m.CooldownUntil, SSHConfigured: m.SSHAlias != "", LastSeen: m.Seen})
	}
	for _, op := range state.Operations {
		providerID := ""
		if op.ProviderID != "" {
			providerID = fingerprint(op.ProviderID)
		}
		b.Operations = append(b.Operations, Operation{ID: fingerprint(op.ID), Workspace: fingerprint(op.AccountID), MachineReference: fingerprint(op.MachineID), Action: Redact(op.Action), State: Redact(op.State), ProviderOperationID: providerID, Error: Redact(op.Error), CreatedAt: op.CreatedAt, UpdatedAt: op.UpdatedAt})
	}
	limit := 100
	if len(state.Events) < limit {
		limit = len(state.Events)
	}
	for _, ev := range state.Events[:limit] {
		machine := Redact(ev.Machine)
		if label, ok := machineLabels[ev.Machine]; ok {
			machine = label
		}
		b.RecentEvents = append(b.RecentEvents, core.Event{At: ev.At, Machine: machine, Action: Redact(ev.Action), Result: Redact(ev.Result)})
	}
	return json.MarshalIndent(b, "", "  ")
}
