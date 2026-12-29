// Package preflight provides read-only local integrity checks for the Control Center.
// It never calls the provider or submits lifecycle operations.
package preflight

import (
	"os"
	"strings"
	"time"

	"instabox.local/controlcenter/internal/core"
)

type Check struct {
	Name   string `json:"name"`
	Status string `json:"status"` // PASS, WARN, FAIL, INFO
	Detail string `json:"detail"`
}

type Report struct {
	GeneratedAt time.Time `json:"generatedAt"`
	Passed      int       `json:"passed"`
	Warnings    int       `json:"warnings"`
	Failed      int       `json:"failed"`
	Checks      []Check   `json:"checks"`
}

type Options struct {
	State            core.State
	Now              time.Time
	DataDir          string
	PersistenceError string
	OpenSSHAvailable bool
	SSHConfigPath    string
}

func add(r *Report, name, status, detail string) {
	r.Checks = append(r.Checks, Check{Name: name, Status: status, Detail: detail})
	switch status {
	case "PASS":
		r.Passed++
	case "WARN":
		r.Warnings++
	case "FAIL":
		r.Failed++
	}
}

func writableDirectory(path string) error {
	if strings.TrimSpace(path) == "" {
		return os.ErrInvalid
	}
	if err := os.MkdirAll(path, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(path, ".instabox-preflight-*")
	if err != nil {
		return err
	}
	name := f.Name()
	_, writeErr := f.Write([]byte("preflight"))
	syncErr := f.Sync()
	closeErr := f.Close()
	removeErr := os.Remove(name)
	for _, candidate := range []error{writeErr, syncErr, closeErr, removeErr} {
		if candidate != nil {
			return candidate
		}
	}
	return nil
}

func checkStateReferences(s core.State) (status, detail string) {
	accounts := make(map[string]bool, len(s.Accounts))
	machines := make(map[string]core.Machine, len(s.Machines))
	for _, a := range s.Accounts {
		if a.ID == "" {
			return "FAIL", "A workspace has an empty internal ID"
		}
		if accounts[a.ID] {
			return "FAIL", "Duplicate workspace identifiers were found"
		}
		accounts[a.ID] = true
	}
	for _, m := range s.Machines {
		if m.Demo {
			continue
		}
		if m.ID == "" {
			return "FAIL", "A provider VPS has an empty internal ID"
		}
		if _, exists := machines[m.ID]; exists {
			return "FAIL", "Duplicate VPS identifiers were found"
		}
		if !accounts[m.Account] {
			return "FAIL", "A provider VPS references a workspace that is not present"
		}
		machines[m.ID] = m
	}
	for _, op := range s.Operations {
		if op.MachineID == "" {
			continue
		}
		if _, exists := machines[op.MachineID]; !exists {
			// Retained operation history may outlive a deleted machine; it is informational.
			continue
		}
		if op.AccountID != "" && !accounts[op.AccountID] {
			return "WARN", "An operation-history row references a workspace no longer in inventory"
		}
	}
	return "PASS", "Workspace and provider VPS references are internally consistent"
}

func checkSchedules(s core.State) (status, detail string) {
	machineIDs := make(map[string]bool, len(s.Machines))
	for _, m := range s.Machines {
		if !m.Demo {
			machineIDs[m.ID] = true
		}
	}
	seen := make(map[string]bool, len(s.Tasks))
	for _, task := range s.Tasks {
		if task.Demo {
			continue
		}
		if task.ID == "" {
			return "FAIL", "A saved automation has an empty identifier"
		}
		if seen[task.ID] {
			return "FAIL", "Duplicate automation identifiers were found"
		}
		seen[task.ID] = true
		if !task.Enabled || task.Paused {
			continue
		}
		if !machineIDs[task.Machine] {
			return "WARN", "An enabled automation targets a VPS that is no longer in inventory"
		}
		action := strings.ToUpper(strings.TrimSpace(task.Action))
		if action != "PAUSE" && action != "RESUME" {
			return "FAIL", "An enabled automation contains an unsupported lifecycle action"
		}
		recurrence := strings.ToUpper(strings.TrimSpace(task.Recurrence))
		if recurrence != "" && recurrence != "ONCE" && recurrence != "DAILY" && recurrence != "WEEKLY" {
			return "FAIL", "An enabled automation contains an unsupported recurrence"
		}
		if task.At.IsZero() {
			return "FAIL", "An enabled automation has no next-run timestamp"
		}
	}
	return "PASS", "Saved automation identifiers, targets and recurrence values are valid"
}

func checkOperations(s core.State, now time.Time) (status, detail string) {
	const pendingAge = 30 * time.Minute
	stuck := 0
	for _, op := range s.Operations {
		state := strings.ToUpper(strings.TrimSpace(op.State))
		switch state {
		case "QUEUED", "SUBMITTING", "SUBMITTED", "VALIDATING", "VERIFYING", "WAITING_FOR_PROVIDER", "RECONCILIATION_REQUIRED":
			updated := op.UpdatedAt
			if updated.IsZero() {
				updated = op.CreatedAt
			}
			if !updated.IsZero() && now.Sub(updated) > pendingAge {
				stuck++
			}
		}
	}
	if stuck > 0 {
		return "WARN", "At least one lifecycle operation has remained pending for more than 30 minutes; inspect Operation Queue and reconcile provider state"
	}
	return "PASS", "No lifecycle operation exceeds the 30-minute local review threshold"
}

// Run performs bounded, read-only checks against the local application state and files.
// It does not perform network requests, read credential contents, or mutate VPS state.
func Run(o Options) Report {
	now := o.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	r := Report{GeneratedAt: now.UTC(), Checks: make([]Check, 0, 7)}

	if err := writableDirectory(o.DataDir); err != nil {
		add(&r, "Application data directory", "FAIL", "The application data directory could not be safely written: "+err.Error())
	} else {
		add(&r, "Application data directory", "PASS", "The application data directory is writable; a temporary test file was removed")
	}
	if strings.TrimSpace(o.PersistenceError) != "" {
		add(&r, "Current-session persistence", "FAIL", "The application reports a recent persistence error; review the application notice before continuing")
	} else {
		add(&r, "Current-session persistence", "PASS", "No current-session persistence error is reported; this is not a full SQLite integrity check")
	}
	status, detail := checkStateReferences(o.State)
	add(&r, "Workspace and VPS references", status, detail)
	status, detail = checkSchedules(o.State)
	add(&r, "Automation consistency", status, detail)
	status, detail = checkOperations(o.State, now)
	add(&r, "Lifecycle operation queue", status, detail)
	if o.OpenSSHAvailable {
		add(&r, "OpenSSH client", "PASS", "ssh.exe is available on this Windows installation")
	} else {
		add(&r, "OpenSSH client", "WARN", "ssh.exe was not found; terminal launch and SSH handshake tests may be unavailable")
	}
	if strings.TrimSpace(o.SSHConfigPath) == "" {
		add(&r, "SSH configuration", "WARN", "The current user's OpenSSH configuration path could not be determined")
	} else if info, err := os.Stat(o.SSHConfigPath); err != nil || info.IsDir() {
		add(&r, "SSH configuration", "WARN", "The configured OpenSSH config file is missing or unreadable")
	} else {
		add(&r, "SSH configuration", "PASS", "The configured OpenSSH config file exists; its contents were not read")
	}
	return r
}
