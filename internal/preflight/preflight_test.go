package preflight

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"instabox.local/controlcenter/internal/core"
)

func TestRunPassesConsistentLocalState(t *testing.T) {
	dir := t.TempDir()
	ssh := filepath.Join(dir, "config")
	if err := os.WriteFile(ssh, []byte("Host test"), 0600); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	s := core.State{
		Accounts:   []core.Account{{ID: "a1", Name: "Workspace"}},
		Machines:   []core.Machine{{ID: "a1/m1", Account: "a1", Name: "box", State: "RUNNING"}},
		Tasks:      []core.Task{{ID: "t1", Machine: "a1/m1", Action: "Pause", At: now.Add(time.Hour), Enabled: true, Recurrence: "ONCE"}},
		Operations: []core.Operation{{ID: "o1", AccountID: "a1", MachineID: "a1/m1", State: "SUCCEEDED", CreatedAt: now, UpdatedAt: now}},
	}
	r := Run(Options{State: s, Now: now, DataDir: dir, OpenSSHAvailable: true, SSHConfigPath: ssh})
	if r.Failed != 0 || r.Warnings != 0 {
		t.Fatalf("unexpected findings: %+v", r)
	}
	if r.Passed != 7 {
		t.Fatalf("passed=%d, want 7", r.Passed)
	}
}

func TestRunFindsDuplicateAndDanglingState(t *testing.T) {
	dir := t.TempDir()
	s := core.State{
		Accounts: []core.Account{{ID: "a1"}, {ID: "a1"}},
		Machines: []core.Machine{{ID: "m1", Account: "missing"}},
		Tasks:    []core.Task{{ID: "t1", Machine: "missing", Action: "Resume", At: time.Now(), Enabled: true, Recurrence: "DAILY"}},
	}
	r := Run(Options{State: s, DataDir: dir, OpenSSHAvailable: true})
	if r.Failed == 0 {
		t.Fatalf("expected consistency failure: %+v", r)
	}
}

func TestRunWarnsOnStuckOperationAndMissingSSH(t *testing.T) {
	dir := t.TempDir()
	now := time.Now().UTC()
	s := core.State{Operations: []core.Operation{{ID: "o1", State: "WAITING_FOR_PROVIDER", CreatedAt: now.Add(-time.Hour), UpdatedAt: now.Add(-time.Hour)}}}
	r := Run(Options{State: s, Now: now, DataDir: dir, OpenSSHAvailable: false})
	if r.Warnings < 2 {
		t.Fatalf("expected stuck operation and OpenSSH warnings: %+v", r)
	}
}

func TestRunReportsPersistenceError(t *testing.T) {
	r := Run(Options{DataDir: t.TempDir(), PersistenceError: "save failed"})
	if r.Failed == 0 {
		t.Fatalf("expected persistence failure: %+v", r)
	}
}
