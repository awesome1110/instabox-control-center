package diagnostics

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"runtime"
	"strings"
	"time"

	"instabox.local/controlcenter/internal/core"
)

var (
	pemBlock = regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]+-----.*?-----END [A-Z0-9 ]+-----`)
	bearer   = regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9._~+/-]+=*`)
	secretKV = regexp.MustCompile(`(?i)(api[_-]?key|access[_-]?token|refresh[_-]?token|authorization|password|passphrase|private[_-]?key)\s*[:=]\s*([^\s,;]+)`)
	urlQuery = regexp.MustCompile(`(?i)(https?://[^\s?]+)\?[^\s]+`)
)

func Redact(input string) string {
	v := pemBlock.ReplaceAllString(input, "[REDACTED PEM MATERIAL]")
	v = bearer.ReplaceAllString(v, "Bearer [REDACTED]")
	v = secretKV.ReplaceAllString(v, "$1=[REDACTED]")
	v = urlQuery.ReplaceAllString(v, "$1?[REDACTED QUERY]")
	v = strings.ReplaceAll(v, "\x00", "")
	if len(v) > 2048 {
		v = v[:2048] + "…[TRUNCATED]"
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
	b := Bundle{Format: "instabox-control-center-diagnostics-v1", GeneratedAt: now.UTC(), ApplicationVersion: version}
	b.Runtime.GoVersion, b.Runtime.OS, b.Runtime.Architecture = runtime.Version(), runtime.GOOS, runtime.GOARCH
	b.Counts.Accounts, b.Counts.Machines, b.Counts.Operations, b.Counts.Schedules, b.Counts.Events = len(state.Accounts), len(state.Machines), len(state.Operations), len(state.Tasks), len(state.Events)
	for _, a := range state.Accounts {
		b.Accounts = append(b.Accounts, Account{Label: Redact(a.Name), Reference: fingerprint(a.ID), Health: Redact(a.Health), Enabled: a.Enabled, LastSync: a.LastSync, RateLimitedUntil: a.RateLimitedUntil})
	}
	for _, m := range state.Machines {
		if m.Demo {
			continue
		}
		b.Machines = append(b.Machines, Machine{Reference: fingerprint(m.ID), Workspace: fingerprint(m.Account), State: m.State, Health: Redact(m.Health), Uncertain: m.Uncertain, CooldownActive: m.CooldownUntil.After(now), CooldownUntil: m.CooldownUntil, SSHConfigured: m.SSHAlias != "", LastSeen: m.Seen})
	}
	for _, op := range state.Operations {
		b.Operations = append(b.Operations, Operation{ID: op.ID, Workspace: fingerprint(op.AccountID), MachineReference: fingerprint(op.MachineID), Action: op.Action, State: op.State, ProviderOperationID: op.ProviderID, Error: Redact(op.Error), CreatedAt: op.CreatedAt, UpdatedAt: op.UpdatedAt})
	}
	limit := 100
	if len(state.Events) < limit {
		limit = len(state.Events)
	}
	for _, ev := range state.Events[:limit] {
		b.RecentEvents = append(b.RecentEvents, core.Event{At: ev.At, Machine: Redact(ev.Machine), Action: Redact(ev.Action), Result: Redact(ev.Result)})
	}
	return json.MarshalIndent(b, "", "  ")
}
