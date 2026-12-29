package core

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	_ "time/tzdata"

	"instabox.local/controlcenter/internal/sshconfig"
)

const Version = "2.1.5"

// SSHCertificateWarningWindow keeps 24-hour certificates out of the expiring
// state immediately after issuance while still giving a useful renewal window.
const SSHCertificateWarningWindow = 2 * time.Hour

// SSHCertificateAutoRenewWindow refreshes managed aliases before their 24-hour
// provider certificate expires. The local Host alias itself is not expiring.
const SSHCertificateAutoRenewWindow = 2 * time.Hour
const SSHCertificateAutoRenewRetry = 5 * time.Minute

type Machine struct {
	ID, ProviderID, Account, Name, Template, Region, State, Health string
	OperationID, ProviderState                                     string
	SSHAlias                                                       string
	SSHAutoOff                                                     bool
	Location                                                       string
	LocationAt                                                     time.Time
	SSHPrivateKeyPath, SSHCertificatePath, SSHKnownHostsPath       string
	SSHHost, SSHUsername                                           string
	SSHPort                                                        int
	DesktopWidth, DesktopHeight                                    int
	SSHCertificateExpiresAt                                        time.Time
	SSHCertificateExpiryNotifiedAt                                 time.Time
	GroupID                                                        string
	Tags                                                           []string
	Favorite                                                       bool
	VCPUs, MemoryMiB, DiskGiB                                      int
	RuntimeReady                                                   bool
	CreatedAt, LastStateChange, LastStartedAt, LastPausedAt        time.Time
	CooldownUntil, CooldownNotifiedAt                              time.Time
	CooldownWarningNotifiedAt                                      time.Time
	CooldownWarningPending                                         bool
	RunStartedAt                                                   time.Time
	MaxRunMinutes                                                  int
	CooldownReason                                                 string
	CooldownNotificationPending                                    bool
	AutoReconnectSSH, SSHReconnectReady                            bool
	AlwaysOn, AlwaysOnDryRun                                       bool
	AlwaysOnLastAttempt                                            time.Time
	AlwaysOnAttempts                                               int
	Demo                                                           bool
	Seen                                                           time.Time
	Sessions                                                       []Session
	Uncertain                                                      bool
}
type Session struct {
	Start, End time.Time
	Source     string
	Confidence string
}
type Account struct {
	ID, Name, Workspace, Health string
	Demo                        bool
	Enabled                     bool
	Next                        time.Time
	LastSync                    time.Time
	Failures                    int
	RateLimitedUntil            time.Time `json:"rateLimitedUntil,omitempty"`
	RateLimitReason             string    `json:"rateLimitReason,omitempty"`
}
type Event struct {
	At                      time.Time
	Machine, Action, Result string
	TaskID                  string `json:"taskId,omitempty"`
}
type Operation struct {
	ID, AccountID, MachineID, ProviderMachineID      string
	Action, State, ProviderID, IdempotencyKey, Error string
	TaskID                                           string `json:"taskId,omitempty"`
	CreatedAt, UpdatedAt                             time.Time
	SubmissionPhaseKnown                             bool   `json:"submissionPhaseKnown,omitempty"`
	SubmissionAttempted                              bool   `json:"submissionAttempted,omitempty"`
	PreviousState                                    string `json:"previousState,omitempty"`
}
type Task struct {
	ID, Machine, Action string
	At                  time.Time // next scheduled instant (UTC)
	Enabled             bool
	Paused              bool `json:"paused,omitempty"`
	Dispatching         bool `json:"dispatching,omitempty"`
	Demo                bool
	Name                string         `json:"name,omitempty"`
	TemplateID          string         `json:"templateId,omitempty"`
	Recurrence          string         `json:"recurrence,omitempty"` // ONCE, DAILY, WEEKLY
	TimeZone            string         `json:"timeZone,omitempty"`
	LocalTime           string         `json:"localTime,omitempty"` // HH:MM in TimeZone
	Weekdays            []time.Weekday `json:"weekdays,omitempty"`
	Runs                int            `json:"runs,omitempty"`
	MissedRuns          int            `json:"missedRuns,omitempty"`
	CreatedAt           time.Time      `json:"createdAt,omitempty"`
	LastRunAt           time.Time      `json:"lastRunAt,omitempty"`
	LastAttemptAt       time.Time      `json:"lastAttemptAt,omitempty"`
	LastResult          string         `json:"lastResult,omitempty"`
	LastError           string         `json:"lastError,omitempty"`
}
type Group struct {
	ID, Name, Color      string
	CreatedAt, UpdatedAt time.Time
}

type SavedView struct {
	ID, Name, Query, StateFilter, AccountID, GroupID, Tag             string
	FavoritesOnly, CooldownOnly, StaleOnly, PendingOnly, SSHReadyOnly bool
	CreatedAt, UpdatedAt                                              time.Time
}

type NotificationRules struct {
	CooldownStart, CooldownWarning, CooldownEnd                            bool
	OperationSuccess, OperationFailure, AccountDegraded, CertificateExpiry bool
	WarningMinutes                                                         int
	QuietHoursEnabled                                                      bool
	QuietStart, QuietEnd, TimeZone                                         string
}

func DefaultNotificationRules() NotificationRules {
	return NotificationRules{CooldownStart: true, CooldownWarning: true, CooldownEnd: true, OperationSuccess: true, OperationFailure: true, AccountDegraded: true, CertificateExpiry: true, WarningMinutes: 10, QuietStart: "22:00", QuietEnd: "07:00", TimeZone: "Local"}
}

// IntelligenceSettings controls resource-threshold alerts. Resource samples are
// evaluated only while the user has the VPS Metrics monitor in the foreground.
type IntelligenceSettings struct {
	ResourceAlertsEnabled bool `json:"resourceAlertsEnabled"`
	CPUWarningPct         int  `json:"cpuWarningPct"`
	MemoryWarningPct      int  `json:"memoryWarningPct"`
}

func DefaultIntelligenceSettings() IntelligenceSettings {
	return IntelligenceSettings{ResourceAlertsEnabled: true, CPUWarningPct: 85, MemoryWarningPct: 90}
}

type State struct {
	Machines          []Machine
	Accounts          []Account
	Events            []Event
	Operations        []Operation
	Tasks             []Task
	Groups            []Group
	SavedViews        []SavedView
	Notifications     NotificationRules
	Intelligence      IntelligenceSettings `json:"intelligence,omitempty"`
	AutomationPaused  bool
	UpdateManifestURL string
	Light             bool
	Poll              int
}

// SSHKeyMaterial contains the long-lived account-scoped OpenSSH key pair.
// Short-lived provider certificates are deliberately not exported; they are reissued after restore.
type SSHKeyMaterial struct {
	Private []byte
	Public  []byte
}

// RemoteDesktopSession contains only transient provider session data. Its URL
// is a bearer credential and is deliberately never persisted in application state.
type RemoteDesktopSession struct {
	Stream          DesktopStream
	Status          DesktopStatus
	RequestedWidth  int
	RequestedHeight int
}

// PortableSnapshot contains the complete user-owned application state and the secrets
// needed to migrate it to another Windows installation. The caller must encrypt it before writing.
type PortableSnapshot struct {
	State       State
	Credentials map[string]string
	SSHKeys     map[string]SSHKeyMaterial
}
type Store interface {
	Load() (State, error)
	Save(State) error
	Close() error
}
type CredentialStore interface {
	SaveCredential(accountID, secret string) error
	LoadCredential(accountID string) (string, error)
	DeleteCredential(accountID string) error
}

type Engine struct {
	mu                sync.Mutex
	st                State
	store             Store
	keys              map[string]string
	api               *API
	err               string
	busy              map[string]bool
	machineBusy       map[string]bool
	operationSem      map[string]chan struct{}
	sshRefreshBusy    map[string]bool
	noAutoAlias       bool // tests only
	caRepairDone      bool
	sshRefreshRetryAt map[string]time.Time
	locBusy           map[string]bool
	locRetryAt        map[string]time.Time
	runtimeBase       map[string]time.Duration
	runtimeAnchor     map[string]time.Time
	stop              chan struct{}
	recoveryDone      chan struct{}
	wg                sync.WaitGroup
	closed            bool
	liveWritesEnabled bool // session-scoped; deliberately never persisted
}

func id() string {
	var b [16]byte
	if _, e := rand.Read(b[:]); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b[:])
}
func keyID(key string) string {
	h := sha256.Sum256([]byte(key))
	return "acct-" + hex.EncodeToString(h[:12])
}

func Seed(now time.Time) State {
	s := State{Poll: 15}
	for i, a := range []string{"Engineering", "Research lab", "QA workspace"} {
		aid := fmt.Sprintf("demo-%d", i)
		s.Accounts = append(s.Accounts, Account{ID: aid, Name: a, Demo: true, Enabled: true, Health: "Demo"})
		for j := 0; j < 4; j++ {
			name := fmt.Sprintf("%s-%02d", []string{"build", "agent", "test"}[i], j+1)
			status := []string{"RUNNING", "RUNNING", "PAUSED", "STOPPED"}[j]
			m := Machine{ID: aid + "/" + name, ProviderID: name, Account: aid, Name: name, Region: []string{"US East", "Europe", "Asia Pacific"}[i], State: status, Health: "Demo", Demo: true, Seen: now}
			if status == "RUNNING" {
				m.Sessions = []Session{{Start: now.Add(-time.Duration(45+i*50+j*25) * time.Minute), End: now, Source: "demo", Confidence: "SIMULATED"}}
			}
			s.Machines = append(s.Machines, m)
		}
	}
	return s
}

// purgeDemoState removes synthetic records created by early preview builds.
// It deliberately preserves all provider-backed accounts, machines and history.
func purgeDemoState(s *State) (map[string]bool, map[string]bool) {
	demoAccounts := map[string]bool{}
	demoMachines := map[string]bool{}
	for _, a := range s.Accounts {
		if a.Demo {
			demoAccounts[a.ID] = true
		}
	}
	for _, m := range s.Machines {
		if m.Demo || demoAccounts[m.Account] {
			demoMachines[m.ID] = true
		}
	}
	accounts := s.Accounts[:0]
	for _, a := range s.Accounts {
		if !a.Demo && !demoAccounts[a.ID] {
			accounts = append(accounts, a)
		}
	}
	s.Accounts = accounts
	machines := s.Machines[:0]
	for _, m := range s.Machines {
		if !m.Demo && !demoAccounts[m.Account] {
			machines = append(machines, m)
		}
	}
	s.Machines = machines
	tasks := s.Tasks[:0]
	for _, t := range s.Tasks {
		if !t.Demo && !demoMachines[t.Machine] {
			tasks = append(tasks, t)
		}
	}
	s.Tasks = tasks
	operations := s.Operations[:0]
	for _, op := range s.Operations {
		if !demoAccounts[op.AccountID] && !demoMachines[op.MachineID] {
			operations = append(operations, op)
		}
	}
	s.Operations = operations
	events := s.Events[:0]
	for _, ev := range s.Events {
		if !strings.Contains(strings.ToUpper(ev.Result), "DEMO VERIFIED") && !strings.Contains(strings.ToUpper(ev.Result), "SIMULATED") {
			events = append(events, ev)
		}
	}
	s.Events = events
	return demoAccounts, demoMachines
}

func New(store Store) (*Engine, error) {
	return NewWithAPI(store, NewAPI())
}

// NewWithAPI allows the provider client to be injected for deterministic contract and recovery tests.
func NewWithAPI(store Store, api *API) (*Engine, error) {
	if api == nil {
		api = NewAPI()
	}
	s, err := store.Load()
	if err != nil {
		return nil, err
	}
	fresh := s.Poll == 0 && len(s.Accounts) == 0 && len(s.Machines) == 0
	if s.Notifications == (NotificationRules{}) {
		s.Notifications = DefaultNotificationRules()
	}
	// Older state files have no intelligence settings. A non-zero threshold pair
	// distinguishes an intentional disabled setting from an unmigrated record.
	if s.Intelligence.CPUWarningPct == 0 && s.Intelligence.MemoryWarningPct == 0 {
		s.Intelligence = DefaultIntelligenceSettings()
	} else {
		if s.Intelligence.CPUWarningPct == 0 {
			s.Intelligence.CPUWarningPct = 85
		}
		if s.Intelligence.MemoryWarningPct == 0 {
			s.Intelligence.MemoryWarningPct = 90
		}
	}
	if s.Poll == 0 {
		// A new installation starts empty. Real VPS inventory is populated only
		// after the user connects an InstaBox workspace and the API returns it.
		s.Poll = 15
	}
	// v0.3/v0.4 preview builds persisted synthetic demo workspaces and VPSs.
	// Remove those records during upgrade so they can never be mistaken for
	// provider inventory. Preserve all non-demo account and machine history.
	demoAccounts, _ := purgeDemoState(&s)
	now := time.Now().UTC()
	for i := range s.Machines {
		m := &s.Machines[i]
		m.Uncertain = !fresh
		if !m.Demo {
			m.Health = "Reconnect required"
		}
	}
	for i := range s.Accounts {
		if !s.Accounts[i].Demo {
			s.Accounts[i].Health = "Reconnect required"
		}
	}
	e := &Engine{st: s, store: store, keys: map[string]string{}, api: api, busy: map[string]bool{}, machineBusy: map[string]bool{}, operationSem: map[string]chan struct{}{}, sshRefreshBusy: map[string]bool{}, sshRefreshRetryAt: map[string]time.Time{}, locBusy: map[string]bool{}, locRetryAt: map[string]time.Time{}, runtimeBase: map[string]time.Duration{}, runtimeAnchor: map[string]time.Time{}, stop: make(chan struct{}), recoveryDone: make(chan struct{})}
	if cs, ok := store.(CredentialStore); ok {
		// Remove any credential references left by the old synthetic demo accounts.
		for aid := range demoAccounts {
			_ = cs.DeleteCredential(aid)
		}
		for _, a := range s.Accounts {
			if a.Demo {
				continue
			}
			key, loadErr := cs.LoadCredential(a.ID)
			if loadErr == nil && key != "" {
				e.keys[a.ID] = key
				for i := range e.st.Accounts {
					if e.st.Accounts[i].ID == a.ID {
						e.st.Accounts[i].Health = "Reconnecting"
						e.st.Accounts[i].Next = now
					}
				}
			}
		}
	}
	// Backfill task mode for v0.3 JSON records, which did not persist the Demo flag.
	for i := range e.st.Tasks {
		task := &e.st.Tasks[i]
		if m, ok := Find(e.st, task.Machine); ok && m.Demo {
			task.Demo = true
		}
		if task.CreatedAt.IsZero() {
			task.CreatedAt = now
		}
		if task.Dispatching {
			task.Dispatching = false
			if task.Recurrence == "" || strings.EqualFold(task.Recurrence, "ONCE") {
				task.Enabled = false
			}
			task.LastResult = "INTERRUPTED · NOT REPLAYED"
			task.LastError = "Application restarted during schedule dispatch. The lifecycle action was not replayed; review provider state before creating another schedule."
			addTaskEvent(&e.st, task.ID, task.Machine, task.Action, task.LastResult+" · "+task.LastError, now)
		}
	}
	for i := range e.st.Operations {
		op := &e.st.Operations[i]
		if activeOperation(op.State) {
			if op.PreviousState == "" {
				op.PreviousState = op.State
			}
			// Old v0.9.1 records did not persist whether the POST had begun.
			// Treat those as ambiguous and never replay them automatically.
			if !op.SubmissionPhaseKnown && op.ProviderID == "" {
				op.SubmissionAttempted = true
			}
			op.State = "INTERRUPTED"
			op.Error = "Application restarted during an operation. Provider state will be reconciled; an ambiguous request will never be replayed automatically."
			op.UpdatedAt = now
			if op.TaskID != "" {
				for ti := range e.st.Tasks {
					task := &e.st.Tasks[ti]
					if task.ID != op.TaskID {
						continue
					}
					task.LastResult = "INTERRUPTED · RECONCILIATION REQUIRED"
					task.LastError = op.Error
					addTaskEvent(&e.st, task.ID, op.MachineID, op.Action, task.LastResult+" · "+op.Error, now)
					break
				}
			}
		}
	}
	for i := range e.st.Machines {
		e.resetRuntimeAnchorLocked(e.st.Machines[i].ID, now)
	}
	activeSchedules, pausedSchedules := 0, 0
	for _, task := range e.st.Tasks {
		if task.Enabled {
			if task.Paused {
				pausedSchedules++
			} else {
				activeSchedules++
			}
		}
	}
	if activeSchedules+pausedSchedules > 0 {
		addEvent(&e.st, "Automation", "Automation startup recovery", fmt.Sprintf("RESTORED %d ACTIVE / %d PAUSED SCHEDULES · DUE RUNS WILL BE REVALIDATED · MISSED RUNS WILL BE SKIPPED", activeSchedules, pausedSchedules), now)
	}
	if err = store.Save(e.st); err != nil {
		return nil, err
	}
	e.wg.Add(1)
	go e.loop()
	// Recover provider operations asynchronously after the engine is ready.
	e.wg.Add(1)
	go e.recoverInterruptedOperations()
	return e, nil
}

func (e *Engine) loop() {
	defer e.wg.Done()
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-e.stop:
			return
		case now := <-t.C:
			e.Tick(now.UTC())
		}
	}
}
func (e *Engine) Close() {
	e.mu.Lock()
	if !e.closed {
		e.closed = true
		close(e.stop)
	}
	e.mu.Unlock()
	e.wg.Wait()
	e.mu.Lock()
	defer e.mu.Unlock()
	_ = e.store.Close()
}
func clone(s State) State {
	n := s
	n.Accounts = append([]Account(nil), s.Accounts...)
	n.Machines = append([]Machine(nil), s.Machines...)
	for i := range n.Machines {
		n.Machines[i].Sessions = append([]Session(nil), s.Machines[i].Sessions...)
		n.Machines[i].Tags = append([]string(nil), s.Machines[i].Tags...)
	}
	n.Events = append([]Event(nil), s.Events...)
	n.Operations = append([]Operation(nil), s.Operations...)
	n.Tasks = append([]Task(nil), s.Tasks...)
	for i := range n.Tasks {
		n.Tasks[i].Weekdays = append([]time.Weekday(nil), s.Tasks[i].Weekdays...)
	}
	n.Groups = append([]Group(nil), s.Groups...)
	n.SavedViews = append([]SavedView(nil), s.SavedViews...)
	return n
}
func (e *Engine) Snapshot() (State, string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return clone(e.st), e.err
}

// change is called with e.mu held. The in-memory state is committed only after persistence succeeds.
func (e *Engine) change(f func(*State) error) error {
	n := clone(e.st)
	if err := f(&n); err != nil {
		return err
	}
	if err := e.store.Save(n); err != nil {
		e.err = "Persistence failed; changes not committed: " + err.Error()
		return err
	}
	e.st = n
	e.err = ""
	return nil
}
func addEvent(s *State, m, a, r string, now time.Time) {
	s.Events = append([]Event{{At: now, Machine: m, Action: a, Result: r}}, s.Events...)
	if len(s.Events) > 5000 {
		s.Events = s.Events[:5000]
	}
}

func addTaskEvent(s *State, taskID, machine, action, result string, now time.Time) {
	addEvent(s, machine, action, result, now)
	if taskID != "" && len(s.Events) > 0 {
		s.Events[0].TaskID = taskID
	}
}

func Observe(m *Machine, state string, now time.Time) {
	// Ignore only observations that are strictly older than the last one. An equal
	// timestamp is legitimate: on Windows the clock ticks coarsely, so a state
	// change can be stamped in the same tick as the previous observation and must
	// not be dropped.
	if !m.Seen.IsZero() && now.Before(m.Seen) {
		return
	}
	continuous := !m.Uncertain && m.State == "RUNNING" && now.Sub(m.Seen) <= 45*time.Second && len(m.Sessions) > 0
	if state == "RUNNING" {
		if continuous {
			m.Sessions[len(m.Sessions)-1].End = now
		} else {
			confidence := "OBSERVATION_BOUNDED"
			if !m.Seen.IsZero() && (m.Uncertain || now.Sub(m.Seen) > 45*time.Second) {
				confidence = "GAP_UNCERTAIN"
			}
			m.Sessions = append(m.Sessions, Session{Start: now, End: now, Source: "poll observation", Confidence: confidence})
		}
	}
	if state != m.State {
		m.LastStateChange = now
		if state == "RUNNING" {
			m.LastStartedAt = now
		}
		if state == "PAUSED" {
			m.LastPausedAt = now
		}
	}
	m.State = state
	m.Seen = now
	m.Uncertain = false
}

// ObserveRemote records the raw provider state and starts an observation-bounded interval.
// It deliberately does not infer an exact start time from machine creation or update timestamps.
func ObserveRemote(m *Machine, remote RemoteMachine, now time.Time) {
	m.ProviderState = remote.State
	Observe(m, Normalize(remote.State), now)
}
func Confidence(m Machine) string {
	if m.Uncertain {
		return "GAP_UNCERTAIN"
	}
	if len(m.Sessions) == 0 {
		return "UNKNOWN"
	}
	confidence := "PROVIDER_EXACT"
	for _, session := range m.Sessions {
		if session.Confidence == "SIMULATED" {
			return "SIMULATED"
		}
		if session.Confidence == "GAP_UNCERTAIN" {
			return "GAP_UNCERTAIN"
		}
		if session.Confidence != "PROVIDER_EXACT" {
			confidence = "OBSERVATION_BOUNDED"
		}
	}
	return confidence
}

func Total(m Machine, from, to time.Time) time.Duration { return TotalAt(m, from, to, false) }
func TotalAt(m Machine, from, to time.Time, includeOpen bool) time.Duration {
	var d time.Duration
	for i, s := range m.Sessions {
		a, b := s.Start, s.End
		if includeOpen && i == len(m.Sessions)-1 && m.State == "RUNNING" && !m.Uncertain && to.After(b) {
			b = to
		}
		if a.Before(from) {
			a = from
		}
		if b.After(to) {
			b = to
		}
		if b.After(a) {
			d += b.Sub(a)
		}
	}
	return d
}
func Current(m Machine) time.Duration { return CurrentAt(m, time.Now().UTC()) }
func CurrentAt(m Machine, now time.Time) time.Duration {
	if m.State != "RUNNING" || m.Uncertain || len(m.Sessions) == 0 {
		return 0
	}
	s := m.Sessions[len(m.Sessions)-1]
	if now.After(s.End) {
		return now.Sub(s.Start)
	}
	return s.End.Sub(s.Start)
}

// resetRuntimeAnchorLocked advances the accumulated monotonic base and starts a fresh in-process anchor.
// e.mu must be held. The persisted UTC interval remains the source of truth across restarts.
func (e *Engine) resetRuntimeAnchorLocked(mid string, now time.Time) {
	i := machineIndex(&e.st, mid)
	if i < 0 {
		delete(e.runtimeBase, mid)
		delete(e.runtimeAnchor, mid)
		return
	}
	m := e.st.Machines[i]
	if m.State != "RUNNING" || m.Uncertain || len(m.Sessions) == 0 {
		delete(e.runtimeBase, mid)
		delete(e.runtimeAnchor, mid)
		return
	}
	base := time.Duration(0)
	last := m.Sessions[len(m.Sessions)-1]
	if anchor, ok := e.runtimeAnchor[mid]; ok {
		base = e.runtimeBase[mid] + time.Since(anchor)
	} else {
		base = now.Sub(last.Start)
	}
	if base < 0 {
		base = 0
	}
	e.runtimeBase[mid] = base
	e.runtimeAnchor[mid] = time.Now()
}

// CurrentDuration uses Go's monotonic clock between successful observations.
func (e *Engine) CurrentDuration(mid string) time.Duration {
	e.mu.Lock()
	defer e.mu.Unlock()
	m, ok := Find(e.st, mid)
	if !ok {
		return 0
	}
	if anchor, ok := e.runtimeAnchor[mid]; ok && m.State == "RUNNING" && !m.Uncertain {
		return e.runtimeBase[mid] + time.Since(anchor)
	}
	return CurrentAt(m, time.Now().UTC())
}

// RuntimeTotal uses the monotonic anchor for the currently open interval and UTC intersections for closed intervals.
func (e *Engine) RuntimeTotal(mid string, from, to time.Time) time.Duration {
	e.mu.Lock()
	defer e.mu.Unlock()
	m, ok := Find(e.st, mid)
	if !ok || len(m.Sessions) == 0 {
		return 0
	}
	if m.State != "RUNNING" || m.Uncertain {
		return TotalAt(m, from, to, false)
	}
	closed := m
	closed.Sessions = append([]Session(nil), m.Sessions[:len(m.Sessions)-1]...)
	total := TotalAt(closed, from, to, false)
	last := m.Sessions[len(m.Sessions)-1]
	elapsed := e.runtimeBase[mid]
	if anchor, ok := e.runtimeAnchor[mid]; ok {
		elapsed += time.Since(anchor)
	} else {
		elapsed = time.Now().UTC().Sub(last.Start)
		if elapsed < 0 {
			elapsed = 0
		}
	}
	end := last.Start.Add(elapsed)
	start := last.Start
	if start.Before(from) {
		start = from
	}
	if end.After(to) {
		end = to
	}
	if end.After(start) {
		total += end.Sub(start)
	}
	return total
}

func Duration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	return fmt.Sprintf("%dh %02dm %02ds", int64(d/time.Hour), int64(d/time.Minute)%60, int64(d/time.Second)%60)
}
func Today(now time.Time) time.Time {
	n := now.In(time.Local)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, n.Location())
}
func Find(s State, mid string) (Machine, bool) {
	for _, m := range s.Machines {
		if m.ID == mid {
			return m, true
		}
	}
	return Machine{}, false
}
func accountName(s State, aid string) string {
	for _, a := range s.Accounts {
		if a.ID == aid {
			return a.Name
		}
	}
	return aid
}
func AccountName(s State, aid string) string { return accountName(s, aid) }
func accountIndex(s *State, aid string) int {
	for i := range s.Accounts {
		if s.Accounts[i].ID == aid {
			return i
		}
	}
	return -1
}
func machineIndex(s *State, mid string) int {
	for i := range s.Machines {
		if s.Machines[i].ID == mid {
			return i
		}
	}
	return -1
}
func activeOperation(state string) bool {
	switch state {
	case "QUEUED", "VALIDATING", "SUBMITTING", "SUBMITTED", "WAITING_FOR_PROVIDER", "VERIFYING", "RECONCILING", "INTERRUPTED", "RECONCILIATION_REQUIRED", "TIMED_OUT":
		return true
	}
	return false
}
func pendingForMachine(s State, mid string) bool {
	for _, op := range s.Operations {
		if op.MachineID == mid && activeOperation(op.State) {
			return true
		}
	}
	return false
}

func act(s *State, mid, action string, now time.Time) error {
	i := machineIndex(s, mid)
	if i < 0 {
		return fmt.Errorf("machine not found")
	}
	m := &s.Machines[i]
	if !m.Demo {
		return fmt.Errorf("use the live operation queue for real machines")
	}
	for _, a := range s.Accounts {
		if a.ID == m.Account && !a.Enabled {
			return fmt.Errorf("account disabled")
		}
	}
	target := ""
	if action == "Pause" && m.State == "RUNNING" {
		target = "PAUSED"
	}
	if action == "Resume" && m.State == "PAUSED" {
		target = "RUNNING"
	}
	if target == "" {
		return fmt.Errorf("machine is not in a state eligible for %s", strings.ToLower(action))
	}
	Observe(m, target, now)
	addEvent(s, m.Name, action, "DEMO VERIFIED", now)
	return nil
}
func (e *Engine) Action(mid, action string) error {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return fmt.Errorf("application is closing")
	}
	i := machineIndex(&e.st, mid)
	if i < 0 {
		e.mu.Unlock()
		return fmt.Errorf("machine not found")
	}
	isDemo := e.st.Machines[i].Demo
	e.mu.Unlock()
	if !isDemo {
		return e.QueueAction(mid, action)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	err := e.change(func(s *State) error { return act(s, mid, action, time.Now().UTC()) })
	if err == nil {
		e.resetRuntimeAnchorLocked(mid, time.Now().UTC())
	}
	return err
}

func (e *Engine) QueueAction(mid, action string) error {
	return e.queueAction(mid, action, "")
}

func (e *Engine) queueScheduledAction(taskID, mid, action string) error {
	if taskID == "" {
		return fmt.Errorf("scheduled action is missing its task identity")
	}
	return e.queueAction(mid, action, taskID)
}

func (e *Engine) queueAction(mid, action, taskID string) error {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return fmt.Errorf("application is closing")
	}
	if !e.liveWritesEnabled {
		e.mu.Unlock()
		return fmt.Errorf("live lifecycle writes are disabled in this engine session; the desktop application must initialize its session authorization before live operations")
	}
	i := machineIndex(&e.st, mid)
	if i < 0 {
		e.mu.Unlock()
		return fmt.Errorf("machine not found")
	}
	m := e.st.Machines[i]
	if taskID != "" {
		if e.st.AutomationPaused {
			e.mu.Unlock()
			return fmt.Errorf("global automation was paused before dispatch")
		}
		validTask := false
		for _, task := range e.st.Tasks {
			if task.ID == taskID && task.Machine == mid && task.Action == action && task.Enabled && !task.Paused && task.Dispatching {
				validTask = true
				break
			}
		}
		if !validTask {
			e.mu.Unlock()
			return fmt.Errorf("scheduled task was paused, cancelled or superseded before dispatch")
		}
	}
	if m.Demo {
		e.mu.Unlock()
		return fmt.Errorf("demo machines use the demo action method")
	}
	ai := accountIndex(&e.st, m.Account)
	if ai < 0 || !e.st.Accounts[ai].Enabled {
		e.mu.Unlock()
		return fmt.Errorf("account is missing or disabled")
	}
	key := e.keys[m.Account]
	if key == "" {
		e.mu.Unlock()
		return fmt.Errorf("account key is not available; reconnect this account")
	}
	if ai >= 0 && e.st.Accounts[ai].RateLimitedUntil.After(time.Now().UTC()) {
		until := e.st.Accounts[ai].RateLimitedUntil.Local().Format("15:04:05 MST")
		e.mu.Unlock()
		return fmt.Errorf("this workspace is rate-limited until %s; other workspaces remain available", until)
	}
	if e.machineBusy[mid] || pendingForMachine(e.st, mid) {
		e.mu.Unlock()
		return fmt.Errorf("another lifecycle operation is already pending for this VPS")
	}
	switch action {
	case "Pause":
		if m.State != "RUNNING" || m.Uncertain {
			e.mu.Unlock()
			return fmt.Errorf("pause requires a freshly verified RUNNING VPS")
		}
	case "Resume":
		if m.State != "PAUSED" || m.Uncertain {
			e.mu.Unlock()
			return fmt.Errorf("resume requires a freshly verified PAUSED VPS")
		}
		if m.CooldownUntil.After(time.Now().UTC()) {
			remaining := time.Until(m.CooldownUntil)
			e.mu.Unlock()
			return fmt.Errorf("InstaBox maximum-runtime cooldown is active for another %s (until %s)", CooldownRemaining(remaining), m.CooldownUntil.Local().Format("15:04:05 MST"))
		}
	default:
		e.mu.Unlock()
		return fmt.Errorf("unsupported lifecycle action")
	}
	op := Operation{ID: id(), AccountID: m.Account, MachineID: m.ID, ProviderMachineID: m.ProviderID, Action: action, State: "QUEUED", IdempotencyKey: id(), TaskID: taskID, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(), SubmissionPhaseKnown: true}
	if err := e.change(func(s *State) error {
		s.Operations = append([]Operation{op}, s.Operations...)
		addTaskEvent(s, taskID, m.Name, action, "QUEUED", op.CreatedAt)
		if taskID != "" {
			for ti := range s.Tasks {
				task := &s.Tasks[ti]
				if task.ID != taskID {
					continue
				}
				task.Dispatching = false
				if task.Recurrence == "" || strings.EqualFold(task.Recurrence, "ONCE") {
					task.Enabled = false
				}
				task.Runs++
				task.LastAttemptAt = op.CreatedAt
				task.LastResult = "QUEUED"
				task.LastError = ""
				break
			}
		}
		return nil
	}); err != nil {
		e.mu.Unlock()
		return err
	}
	e.machineBusy[mid] = true
	e.launchOperationLocked(op.ID, key, m.Account)
	e.mu.Unlock()
	return nil
}

func (e *Engine) accountSemaphoreLocked(accountID string) chan struct{} {
	sem := e.operationSem[accountID]
	if sem == nil {
		sem = make(chan struct{}, 3)
		e.operationSem[accountID] = sem
	}
	return sem
}

func (e *Engine) recoverInterruptedOperations() {
	defer e.wg.Done()
	defer close(e.recoveryDone)
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return
	}
	ops := append([]Operation(nil), e.st.Operations...)
	for _, op := range ops {
		if !activeOperation(op.State) || e.machineBusy[op.MachineID] {
			continue
		}
		key := e.keys[op.AccountID]
		if key == "" {
			continue
		}
		if ai := accountIndex(&e.st, op.AccountID); ai >= 0 {
			a := e.st.Accounts[ai]
			if !a.Enabled || a.RateLimitedUntil.After(time.Now().UTC()) {
				continue
			}
		}
		e.machineBusy[op.MachineID] = true
		if err := e.change(func(s *State) error {
			for i := range s.Operations {
				if s.Operations[i].ID == op.ID {
					s.Operations[i].State = "RECONCILING"
					s.Operations[i].Error = "Startup recovery is checking provider state only. Pending lifecycle commands are never submitted automatically on startup."
					s.Operations[i].UpdatedAt = time.Now().UTC()
				}
			}
			return nil
		}); err != nil {
			delete(e.machineBusy, op.MachineID)
			continue
		}
		e.launchReconciliationLocked(op.ID, key, op.AccountID)
	}
	e.mu.Unlock()
}

func (e *Engine) launchReconciliationLocked(opID, key, accountID string) {
	if e.closed {
		for _, op := range e.st.Operations {
			if op.ID == opID {
				delete(e.machineBusy, op.MachineID)
				break
			}
		}
		return
	}
	sem := e.accountSemaphoreLocked(accountID)
	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		select {
		case sem <- struct{}{}:
			defer func() { <-sem }()
			e.reconcileOperationBody(opID, key)
		case <-e.stop:
			e.mu.Lock()
			for _, op := range e.st.Operations {
				if op.ID == opID {
					delete(e.machineBusy, op.MachineID)
					break
				}
			}
			e.mu.Unlock()
		}
	}()
}

func (e *Engine) markSubmissionAttempted(opID string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.change(func(s *State) error {
		for i := range s.Operations {
			op := &s.Operations[i]
			if op.ID == opID {
				op.SubmissionPhaseKnown = true
				op.SubmissionAttempted = true
				op.State = "SUBMITTING"
				op.UpdatedAt = time.Now().UTC()
				addTaskEvent(s, op.TaskID, op.MachineID, op.Action, "SUBMISSION ATTEMPT DURABLY RECORDED", op.UpdatedAt)
				return nil
			}
		}
		return fmt.Errorf("operation not found")
	})
}

func (e *Engine) launchOperationLocked(opID, key, accountID string) {
	if e.closed {
		for _, op := range e.st.Operations {
			if op.ID == opID {
				delete(e.machineBusy, op.MachineID)
				break
			}
		}
		return
	}
	sem := e.accountSemaphoreLocked(accountID)
	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		select {
		case sem <- struct{}{}:
			defer func() { <-sem }()
			e.executeOperationBody(opID, key)
		case <-e.stop:
			e.finishOperation(opID, "INTERRUPTED", "Application is exiting before this queued operation was submitted.", nil)
		}
	}()
}

func (e *Engine) setOperation(opID, state, providerID, message string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.change(func(s *State) error {
		for i := range s.Operations {
			op := &s.Operations[i]
			if op.ID == opID {
				if state != "" {
					op.State = state
				}
				if providerID != "" {
					op.ProviderID = providerID
				}
				if message != "" {
					op.Error = message
				}
				op.UpdatedAt = time.Now().UTC()
				addTaskEvent(s, op.TaskID, op.MachineID, op.Action, op.State, op.UpdatedAt)
				return nil
			}
		}
		return fmt.Errorf("operation not found")
	})
}
func (e *Engine) finishOperation(opID, state, message string, remote *RemoteMachine) {
	e.mu.Lock()
	defer e.mu.Unlock()
	_ = e.change(func(s *State) error {
		for i := range s.Operations {
			op := &s.Operations[i]
			if op.ID != opID {
				continue
			}
			op.State, op.Error, op.UpdatedAt = state, message, time.Now().UTC()
			if remote != nil {
				mi := machineIndex(s, op.MachineID)
				if mi >= 0 {
					r := *remote
					m := &s.Machines[mi]
					m.Name, m.Template, m.Region = r.Name, r.Template.ID, r.Region
					m.VCPUs, m.MemoryMiB = r.Spec.VCPUs, r.Spec.MemMiB
					m.DiskGiB = r.Spec.PersistentDiskGiB + r.Spec.RootDiskGiB
					m.OperationID, m.RuntimeReady = r.OperationID, r.Runtime.Ready
					ObserveRemote(m, r, time.Now().UTC())
					m.Health = "Connected"
				}
			}
			addTaskEvent(s, op.TaskID, op.MachineID, op.Action, state+func() string {
				if message != "" {
					return ": " + message
				}
				return ""
			}(), op.UpdatedAt)
			if op.TaskID != "" {
				for ti := range s.Tasks {
					task := &s.Tasks[ti]
					if task.ID != op.TaskID {
						continue
					}
					task.LastRunAt = op.UpdatedAt
					task.LastResult = state
					if state == "SUCCEEDED" {
						task.LastError = ""
					} else {
						task.LastError = message
					}
					break
				}
			}
			return nil
		}
		return fmt.Errorf("operation not found")
	})
	for i := range e.st.Operations {
		if e.st.Operations[i].ID == opID {
			e.resetRuntimeAnchorLocked(e.st.Operations[i].MachineID, time.Now().UTC())
			delete(e.machineBusy, e.st.Operations[i].MachineID)
			break
		}
	}
}

func (e *Engine) credentialForSubmission(accountID string) (string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	ai := accountIndex(&e.st, accountID)
	if ai < 0 || !e.st.Accounts[ai].Enabled {
		return "", fmt.Errorf("account is missing or disabled")
	}
	key := e.keys[accountID]
	if key == "" {
		return "", fmt.Errorf("account credential is unavailable")
	}
	if e.st.Accounts[ai].RateLimitedUntil.After(time.Now().UTC()) {
		return "", fmt.Errorf("workspace API rate limit remains active until %s", e.st.Accounts[ai].RateLimitedUntil.Local().Format("15:04:05 MST"))
	}
	return key, nil
}

func (e *Engine) finishCooldownOperation(opID, machineID string, ae *APIError) {
	if ae == nil {
		return
	}
	until := ae.CooldownUntil
	if until.IsZero() && ae.RetryAfter > 0 {
		until = time.Now().UTC().Add(ae.RetryAfter)
	}
	if !until.IsZero() {
		_ = e.recordCooldown(machineID, until, "Provider maximum-runtime cooldown")
	}
	message := "Provider maximum-runtime cooldown is active"
	if !until.IsZero() {
		message += " until " + until.Local().Format("2006-01-02 15:04:05 MST")
	} else if ae.RetryAfter > 0 {
		message += " for " + CooldownRemaining(ae.RetryAfter)
	}
	e.finishOperation(opID, "COOLDOWN", message, nil)
}

func (e *Engine) executeOperationBody(opID, key string) {
	defer func() {
		e.mu.Lock()
		for _, op := range e.st.Operations {
			if op.ID == opID {
				delete(e.machineBusy, op.MachineID)
				break
			}
		}
		e.mu.Unlock()
	}()
	e.mu.Lock()
	var op Operation
	for _, v := range e.st.Operations {
		if v.ID == opID {
			op = v
			break
		}
	}
	e.mu.Unlock()
	if op.ID == "" {
		return
	}
	if op.ProviderID == "" {
		var credentialErr error
		key, credentialErr = e.credentialForSubmission(op.AccountID)
		if credentialErr != nil {
			e.finishOperation(opID, "FAILED", credentialErr.Error(), nil)
			return
		}
	}
	if op.ProviderID == "" {
		_ = e.setOperation(opID, "VALIDATING", "", "")
		current, err := e.api.Machine(key, op.ProviderMachineID)
		if err != nil {
			e.recordAccountAPIError(op.AccountID, err)
			if ae, ok := err.(*APIError); ok && ae.Code == "machine_cooldown" && op.Action == "Resume" {
				e.finishCooldownOperation(opID, op.MachineID, ae)
			} else {
				e.finishOperation(opID, "FAILED", err.Error(), nil)
			}
			return
		}
		currentState := Normalize(current.State)
		target := "PAUSED"
		if op.Action == "Resume" {
			target = "RUNNING"
		}
		if currentState == target {
			e.finishOperation(opID, "SUCCEEDED", "Provider already reports the requested state.", &current)
			return
		}
		expected := "RUNNING"
		if op.Action == "Resume" {
			expected = "PAUSED"
		}
		if currentState != expected {
			e.finishOperation(opID, "FAILED", "Provider state changed before submission: "+currentState, &current)
			return
		}
		key, err = e.credentialForSubmission(op.AccountID)
		if err != nil {
			e.finishOperation(opID, "FAILED", err.Error(), nil)
			return
		}
		// Persist the submission boundary before sending the non-idempotent request.
		// A crash after this point is treated as ambiguous and is reconciled read-only.
		if err = e.markSubmissionAttempted(opID); err != nil {
			e.finishOperation(opID, "FAILED", "Could not durably record submission boundary: "+err.Error(), nil)
			return
		}
		providerOp, err := e.api.SubmitLifecycle(key, op.ProviderMachineID, op.Action, op.IdempotencyKey)
		if err != nil {
			e.recordAccountAPIError(op.AccountID, err)
			if ae, ok := err.(*APIError); ok && ae.Code == "machine_cooldown" && op.Action == "Resume" {
				e.finishCooldownOperation(opID, op.MachineID, ae)
				return
			} else if ae, ok := err.(*APIError); ok && ae.Code == "operation_conflict" && ae.OperationID != "" {
				op.ProviderID = ae.OperationID
				_ = e.setOperation(opID, "WAITING_FOR_PROVIDER", op.ProviderID, "Provider reported an existing operation; tracking it before verifying the requested target state.")
			} else if strings.Contains(strings.ToLower(err.Error()), "outcome may be unknown") || strings.Contains(strings.ToLower(err.Error()), "accepted request but returned an invalid operation identity") {
				e.finishOperation(opID, "RECONCILIATION_REQUIRED", "Submission outcome unknown. Retry only with the same idempotency key. "+err.Error(), nil)
				return
			} else {
				e.finishOperation(opID, "FAILED", err.Error(), nil)
				return
			}
		} else {
			if err = e.setOperation(opID, "SUBMITTED", providerOp.ID, ""); err != nil {
				return
			}
			op.ProviderID = providerOp.ID
		}
	}
	_ = e.setOperation(opID, "WAITING_FOR_PROVIDER", op.ProviderID, "")
	for attempts := 0; attempts < 12; attempts++ {
		providerOp, err := e.api.Operation(key, op.ProviderID)
		if err != nil {
			e.recordAccountAPIError(op.AccountID, err)
			e.finishOperation(opID, "RECONCILIATION_REQUIRED", "Could not confirm provider operation. "+err.Error(), nil)
			return
		}
		if providerOp.MachineID != "" && providerOp.MachineID != op.ProviderMachineID {
			e.finishOperation(opID, "RECONCILIATION_REQUIRED", "Provider operation belongs to a different machine; refusing to apply its result.", nil)
			return
		}
		expectedType := "suspend"
		if op.Action == "Resume" {
			expectedType = "resume"
		}
		if providerOp.Type != "" && !strings.EqualFold(providerOp.Type, expectedType) {
			e.finishOperation(opID, "RECONCILIATION_REQUIRED", "Provider operation type does not match the requested lifecycle action.", nil)
			return
		}
		switch strings.ToLower(providerOp.State) {
		case "succeeded":
			_ = e.setOperation(opID, "VERIFYING", op.ProviderID, "")
			m, getErr := e.api.Machine(key, op.ProviderMachineID)
			if getErr != nil {
				e.recordAccountAPIError(op.AccountID, getErr)
				e.finishOperation(opID, "RECONCILIATION_REQUIRED", "Operation succeeded but final machine state could not be read: "+getErr.Error(), nil)
				return
			}
			target := "PAUSED"
			if op.Action == "Resume" {
				target = "RUNNING"
			}
			if Normalize(m.State) != target {
				e.finishOperation(opID, "RECONCILIATION_REQUIRED", "Provider operation succeeded but machine state is "+Normalize(m.State)+", not "+target, &m)
				return
			}
			e.finishOperation(opID, "SUCCEEDED", "Final provider state verified.", &m)
			if op.Action == "Resume" {
				// InstaBox SSH certificates are short-lived. Renew the certificate
				// after a successful resume so a saved plain-OpenSSH alias works.
				e.refreshSSHCertificateAfterResume(op.MachineID)
			}
			return
		case "failed":
			msg := "Provider operation failed"
			if len(providerOp.Error) > 0 && string(providerOp.Error) != "null" {
				msg = string(providerOp.Error)
			}
			e.finishOperation(opID, "FAILED", msg, nil)
			return
		case "queued", "running", "starting", "working", "":
			// The documented wait=25s long poll returns when state/phase changes or the wait expires.
		default:
			e.finishOperation(opID, "RECONCILIATION_REQUIRED", "Unknown provider operation state: "+providerOp.State, nil)
			return
		}
	}
	e.finishOperation(opID, "TIMED_OUT", "Operation is still pending. Use Reconcile to continue checking the same provider operation.", nil)
}

func (e *Engine) ReconcileOperation(opID string) error {
	e.mu.Lock()
	var op Operation
	for _, v := range e.st.Operations {
		if v.ID == opID {
			op = v
			break
		}
	}
	if op.ID == "" {
		e.mu.Unlock()
		return fmt.Errorf("operation not found")
	}
	if !activeOperation(op.State) && op.State != "TIMED_OUT" {
		e.mu.Unlock()
		return fmt.Errorf("operation is already terminal")
	}
	key := e.keys[op.AccountID]
	if key == "" {
		e.mu.Unlock()
		return fmt.Errorf("reconnect the account before reconciling")
	}
	if ai := accountIndex(&e.st, op.AccountID); ai >= 0 && e.st.Accounts[ai].RateLimitedUntil.After(time.Now().UTC()) {
		until := e.st.Accounts[ai].RateLimitedUntil.Local().Format("15:04:05 MST")
		e.mu.Unlock()
		return fmt.Errorf("workspace API rate limit remains active until %s", until)
	}
	if e.machineBusy[op.MachineID] {
		e.mu.Unlock()
		return fmt.Errorf("operation is already being checked")
	}
	e.machineBusy[op.MachineID] = true
	if err := e.change(func(s *State) error {
		for i := range s.Operations {
			if s.Operations[i].ID == opID {
				s.Operations[i].State = "RECONCILING"
				s.Operations[i].UpdatedAt = time.Now().UTC()
				s.Operations[i].Error = "Read-only provider reconciliation in progress; no lifecycle request will be resubmitted."
			}
		}
		return nil
	}); err != nil {
		delete(e.machineBusy, op.MachineID)
		e.mu.Unlock()
		return err
	}
	e.launchReconciliationLocked(opID, key, op.AccountID)
	e.mu.Unlock()
	return nil
}

func (e *Engine) reconcileOperationBody(opID, key string) {
	defer func() {
		e.mu.Lock()
		for _, op := range e.st.Operations {
			if op.ID == opID {
				delete(e.machineBusy, op.MachineID)
				break
			}
		}
		e.mu.Unlock()
	}()
	e.mu.Lock()
	var op Operation
	for _, v := range e.st.Operations {
		if v.ID == opID {
			op = v
			break
		}
	}
	e.mu.Unlock()
	if op.ID == "" {
		return
	}
	if op.ProviderID == "" {
		remote, err := e.api.Machine(key, op.ProviderMachineID)
		if err != nil {
			e.recordAccountAPIError(op.AccountID, err)
			state := "RECONCILIATION_REQUIRED"
			if isWorkspaceRateLimitError(err) {
				state = "INTERRUPTED"
			}
			e.finishOperation(opID, state, "Could not read current provider state. Read-only reconciliation will be deferred when rate-limited. No lifecycle request was sent again. "+err.Error(), nil)
			return
		}
		if remote.OperationID != "" {
			op.ProviderID = remote.OperationID
			_ = e.setOperation(opID, "WAITING_FOR_PROVIDER", remote.OperationID, "Provider machine details exposed an operation ID; checking that operation.")
		} else {
			state := Normalize(remote.State)
			target, source := operationStates(op.Action)
			if state == target {
				e.finishOperation(opID, "SUCCEEDED", "Current provider machine state matches the requested target; verified read-only after interruption.", &remote)
				if op.Action == "Resume" {
					e.refreshSSHCertificateAfterResume(op.MachineID)
				}
				return
			}
			if state == source {
				e.finishOperation(opID, "RECONCILIATION_REQUIRED", "Provider still reports the original state and exposes no operation ID. The submission outcome cannot be proven; no automatic retry was sent. Resolve this operation explicitly after reviewing the provider dashboard.", &remote)
				return
			}
			e.finishOperation(opID, "RECONCILIATION_REQUIRED", "Provider reports state "+state+"; it does not prove success or non-submission. No retry was sent.", &remote)
			return
		}
	}
	providerOp, err := e.api.Operation(key, op.ProviderID)
	if err != nil {
		e.recordAccountAPIError(op.AccountID, err)
		state := "RECONCILIATION_REQUIRED"
		if isWorkspaceRateLimitError(err) {
			state = "INTERRUPTED"
		}
		e.finishOperation(opID, state, "Could not confirm provider operation. Read-only reconciliation will be deferred when rate-limited. No lifecycle request was resubmitted. "+err.Error(), nil)
		return
	}
	if providerOp.ID != "" && providerOp.ID != op.ProviderID || providerOp.MachineID != "" && providerOp.MachineID != op.ProviderMachineID {
		e.finishOperation(opID, "RECONCILIATION_REQUIRED", "Provider operation identity does not match this workspace/machine; refusing to apply its result.", nil)
		return
	}
	expectedType := "suspend"
	if op.Action == "Resume" {
		expectedType = "resume"
	}
	if providerOp.Type != "" && !strings.EqualFold(providerOp.Type, expectedType) {
		e.finishOperation(opID, "RECONCILIATION_REQUIRED", "Provider operation type does not match the requested action.", nil)
		return
	}
	switch strings.ToLower(providerOp.State) {
	case "succeeded":
		remote, getErr := e.api.Machine(key, op.ProviderMachineID)
		if getErr != nil {
			e.recordAccountAPIError(op.AccountID, getErr)
			state := "RECONCILIATION_REQUIRED"
			if isWorkspaceRateLimitError(getErr) {
				state = "INTERRUPTED"
			}
			e.finishOperation(opID, state, "Provider operation succeeded but final machine state could not be read; read-only verification will be deferred when rate-limited: "+getErr.Error(), nil)
			return
		}
		target, _ := operationStates(op.Action)
		if Normalize(remote.State) != target {
			e.finishOperation(opID, "RECONCILIATION_REQUIRED", "Provider operation succeeded but machine state is "+Normalize(remote.State)+", not "+target, &remote)
			return
		}
		e.finishOperation(opID, "SUCCEEDED", "Provider operation and final machine state verified during read-only reconciliation.", &remote)
		if op.Action == "Resume" {
			e.refreshSSHCertificateAfterResume(op.MachineID)
		}
	case "failed":
		msg := "Provider operation failed"
		if len(providerOp.Error) > 0 && string(providerOp.Error) != "null" {
			msg = string(providerOp.Error)
		}
		e.finishOperation(opID, "FAILED", msg, nil)
	case "queued", "running", "starting", "working", "":
		_ = e.setOperation(opID, "WAITING_FOR_PROVIDER", op.ProviderID, "Provider operation is still pending. Select Check provider status to query again.")
	default:
		e.finishOperation(opID, "RECONCILIATION_REQUIRED", "Unknown provider operation state: "+providerOp.State, nil)
	}
}

func operationStates(action string) (target, source string) {
	if action == "Pause" {
		return "PAUSED", "RUNNING"
	}
	if action == "Resume" {
		return "RUNNING", "PAUSED"
	}
	return "", ""
}

// ResolveOperation explicitly closes an ambiguous operation only after a fresh provider read.
// NOT_APPLIED requires the original source state and no provider operation ID. COMPLETED requires target state.
func (e *Engine) ResolveOperation(opID, resolution string) error {
	e.mu.Lock()
	var op Operation
	for _, candidate := range e.st.Operations {
		if candidate.ID == opID {
			op = candidate
			break
		}
	}
	if op.ID == "" {
		e.mu.Unlock()
		return fmt.Errorf("operation not found")
	}
	if op.State != "RECONCILIATION_REQUIRED" && op.State != "INTERRUPTED" && op.State != "TIMED_OUT" {
		e.mu.Unlock()
		return fmt.Errorf("only unresolved operations can be manually resolved")
	}
	if resolution != "COMPLETED" && resolution != "NOT_APPLIED" {
		e.mu.Unlock()
		return fmt.Errorf("resolution must be COMPLETED or NOT_APPLIED")
	}
	key := e.keys[op.AccountID]
	if key == "" {
		e.mu.Unlock()
		return fmt.Errorf("reconnect the owning workspace before resolving")
	}
	if ai := accountIndex(&e.st, op.AccountID); ai >= 0 && e.st.Accounts[ai].RateLimitedUntil.After(time.Now().UTC()) {
		until := e.st.Accounts[ai].RateLimitedUntil.Local().Format("15:04:05 MST")
		e.mu.Unlock()
		return fmt.Errorf("workspace API rate limit remains active until %s", until)
	}
	if e.machineBusy[op.MachineID] {
		e.mu.Unlock()
		return fmt.Errorf("machine is already being checked")
	}
	e.machineBusy[op.MachineID] = true
	e.mu.Unlock()
	remote, err := e.api.Machine(key, op.ProviderMachineID)
	if err != nil {
		e.recordAccountAPIError(op.AccountID, err)
		e.mu.Lock()
		delete(e.machineBusy, op.MachineID)
		e.mu.Unlock()
		return fmt.Errorf("could not verify current provider state: %w", err)
	}
	target, source := operationStates(op.Action)
	state := Normalize(remote.State)
	switch resolution {
	case "COMPLETED":
		if state != target {
			e.mu.Lock()
			delete(e.machineBusy, op.MachineID)
			e.mu.Unlock()
			return fmt.Errorf("cannot mark completed: provider state is %s, expected %s", state, target)
		}
		e.finishOperation(opID, "SUCCEEDED", "User resolved after fresh provider state matched the requested target.", &remote)
	case "NOT_APPLIED":
		if state != source || remote.OperationID != "" || op.ProviderID != "" {
			e.mu.Lock()
			delete(e.machineBusy, op.MachineID)
			e.mu.Unlock()
			return fmt.Errorf("cannot close as not applied: provider state is %s or an operation ID exists", state)
		}
		e.finishOperation(opID, "NOT_APPLIED", "User explicitly closed this ambiguous request after fresh provider state matched the original state; no retry was issued.", &remote)
	}
	return nil
}

func (e *Engine) ActionBulk(machineIDs []string, action string) []error {
	var errs []error
	for _, mid := range machineIDs {
		if err := e.Action(mid, action); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", mid, err))
		}
	}
	return errs
}

// NextScheduledOccurrence resolves a local wall-clock schedule to the next UTC
// instant. On a DST fall-back repeated time, the first occurrence is used; on a
// spring-forward gap, that day's occurrence is skipped rather than shifted.
func NextScheduledOccurrence(after time.Time, recurrence, zone, localTime string, weekdays []time.Weekday) (time.Time, error) {
	recurrence = strings.ToUpper(strings.TrimSpace(recurrence))
	if recurrence != "DAILY" && recurrence != "WEEKLY" {
		return time.Time{}, fmt.Errorf("recurrence must be DAILY or WEEKLY")
	}
	parts := strings.Split(strings.TrimSpace(localTime), ":")
	if len(parts) != 2 {
		return time.Time{}, fmt.Errorf("local time must use HH:MM")
	}
	hour, e1 := strconv.Atoi(parts[0])
	minute, e2 := strconv.Atoi(parts[1])
	if e1 != nil || e2 != nil || hour < 0 || hour > 23 || minute < 0 || minute > 59 {
		return time.Time{}, fmt.Errorf("local time must be a valid HH:MM value")
	}
	var loc *time.Location
	var err error
	if zone == "" || strings.EqualFold(zone, "Local") {
		loc = time.Local
	} else {
		loc, err = time.LoadLocation(zone)
		if err != nil {
			return time.Time{}, fmt.Errorf("unknown IANA time zone %q", zone)
		}
	}
	daySet := map[time.Weekday]bool{}
	for _, day := range weekdays {
		if day < time.Sunday || day > time.Saturday {
			return time.Time{}, fmt.Errorf("invalid weekday")
		}
		daySet[day] = true
	}
	if recurrence == "WEEKLY" && len(daySet) == 0 {
		return time.Time{}, fmt.Errorf("select at least one weekday for a weekly schedule")
	}
	localAfter := after.In(loc)
	// Search by local calendar date. Searching UTC minutes within each local
	// date avoids Go's unspecified choice for ambiguous wall-clock times.
	for offset := 0; offset < 15; offset++ {
		date := time.Date(localAfter.Year(), localAfter.Month(), localAfter.Day()+offset, 12, 0, 0, 0, loc)
		if recurrence == "WEEKLY" && !daySet[date.Weekday()] {
			continue
		}
		midnight := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, loc)
		start := midnight.Add(-2 * time.Hour)
		end := midnight.Add(26 * time.Hour)
		var candidate time.Time
		for instant := start; instant.Before(end); instant = instant.Add(time.Minute) {
			local := instant.In(loc)
			if local.Year() == date.Year() && local.Month() == date.Month() && local.Day() == date.Day() && local.Hour() == hour && local.Minute() == minute {
				candidate = instant
				break // first occurrence on a fall-back day
			}
		}
		if !candidate.IsZero() && candidate.After(after) {
			return candidate.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("could not resolve the next schedule occurrence")
}

func FormatWeekdays(days []time.Weekday) string {
	labels := map[time.Weekday]string{time.Sunday: "SUN", time.Monday: "MON", time.Tuesday: "TUE", time.Wednesday: "WED", time.Thursday: "THU", time.Friday: "FRI", time.Saturday: "SAT"}
	parts := make([]string, 0, len(days))
	for _, day := range days {
		if label, ok := labels[day]; ok {
			parts = append(parts, label)
		}
	}
	return strings.Join(parts, ",")
}

func ParseWeekdays(value string) ([]time.Weekday, error) {
	names := map[string]time.Weekday{"SUN": time.Sunday, "SUNDAY": time.Sunday, "MON": time.Monday, "MONDAY": time.Monday, "TUE": time.Tuesday, "TUESDAY": time.Tuesday, "WED": time.Wednesday, "WEDNESDAY": time.Wednesday, "THU": time.Thursday, "THURSDAY": time.Thursday, "FRI": time.Friday, "FRIDAY": time.Friday, "SAT": time.Saturday, "SATURDAY": time.Saturday}
	seen := map[time.Weekday]bool{}
	var days []time.Weekday
	for _, raw := range strings.Split(value, ",") {
		name := strings.ToUpper(strings.TrimSpace(raw))
		if name == "" {
			continue
		}
		day, ok := names[name]
		if !ok {
			return nil, fmt.Errorf("unknown weekday %q; use MON,TUE,WED,THU,FRI,SAT,SUN", name)
		}
		if !seen[day] {
			seen[day] = true
			days = append(days, day)
		}
	}
	if len(days) == 0 {
		return nil, fmt.Errorf("enter at least one weekday, e.g. MON,WED,FRI")
	}
	sort.Slice(days, func(i, j int) bool { return days[i] < days[j] })
	return days, nil
}

func (e *Engine) ScheduleRecurring(mid, action, recurrence, zone, localTime string, weekdays []time.Weekday) error {
	return e.ScheduleRecurringNamed(mid, action, recurrence, zone, localTime, weekdays, "", "")
}

func (e *Engine) ScheduleRecurringNamed(mid, action, recurrence, zone, localTime string, weekdays []time.Weekday, name, templateID string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.change(func(s *State) error {
		m, ok := Find(*s, mid)
		if !ok || (action != "Pause" && action != "Resume") {
			return fmt.Errorf("invalid recurring schedule")
		}
		if s.AutomationPaused {
			return fmt.Errorf("global automation is paused; resume it before creating a schedule")
		}
		if !m.Demo {
			ai := accountIndex(s, m.Account)
			if ai < 0 || !s.Accounts[ai].Enabled || e.keys[m.Account] == "" {
				return fmt.Errorf("live account must be connected and enabled before scheduling")
			}
		}
		now := time.Now().UTC()
		next, err := NextScheduledOccurrence(now, recurrence, zone, localTime, weekdays)
		if err != nil {
			return err
		}
		tz := zone
		if tz == "" {
			tz = "Local"
		}
		if name == "" {
			name = strings.ToUpper(recurrence) + " " + strings.ToLower(action)
		}
		name = strings.TrimSpace(name)
		if len([]rune(name)) > 64 || strings.ContainsAny(name, "\r\n\x00") {
			return fmt.Errorf("schedule name must be at most 64 characters")
		}
		dayCopy := append([]time.Weekday(nil), weekdays...)
		task := Task{ID: id(), Machine: mid, Action: action, Name: name, TemplateID: templateID, At: next, Enabled: true, Demo: m.Demo, Recurrence: strings.ToUpper(recurrence), TimeZone: tz, LocalTime: localTime, Weekdays: dayCopy, CreatedAt: now}
		if conflict := scheduleConflict(*s, task, ""); conflict != "" {
			return fmt.Errorf("schedule conflicts with %s", conflict)
		}
		s.Tasks = append(s.Tasks, task)
		addTaskEvent(s, task.ID, m.Name, "Schedule "+action, "CREATED · "+task.Name+" · "+task.Recurrence+" · "+task.LocalTime+" "+task.TimeZone, now)
		return nil
	})
}

func (e *Engine) Schedule(mid, action string, at time.Time) error {
	return e.ScheduleNamed(mid, action, at, "")
}

func (e *Engine) ScheduleNamed(mid, action string, at time.Time, name string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.change(func(s *State) error {
		m, ok := Find(*s, mid)
		if !ok || !at.After(time.Now()) || (action != "Pause" && action != "Resume") {
			return fmt.Errorf("invalid one-time schedule")
		}
		if s.AutomationPaused {
			return fmt.Errorf("global automation is paused; resume it before creating a schedule")
		}
		if !m.Demo {
			ai := accountIndex(s, m.Account)
			if ai < 0 || !s.Accounts[ai].Enabled || e.keys[m.Account] == "" {
				return fmt.Errorf("live account must be connected and enabled before scheduling")
			}
		}
		if name == "" {
			name = "One-time " + strings.ToLower(action)
		}
		name = strings.TrimSpace(name)
		if len([]rune(name)) > 64 || strings.ContainsAny(name, "\r\n\x00") {
			return fmt.Errorf("schedule name must be at most 64 characters")
		}
		now := time.Now().UTC()
		task := Task{ID: id(), Machine: mid, Action: action, Name: name, At: at.UTC(), Enabled: true, Demo: m.Demo, Recurrence: "ONCE", TimeZone: "Local", CreatedAt: now}
		if conflict := scheduleConflict(*s, task, ""); conflict != "" {
			return fmt.Errorf("schedule conflicts with %s", conflict)
		}
		s.Tasks = append(s.Tasks, task)
		addTaskEvent(s, task.ID, m.Name, "Schedule "+action, "CREATED · "+task.Name+" · ONCE · "+at.Local().Format("2006-01-02 15:04:05 MST"), now)
		return nil
	})
}

// SetTaskPaused temporarily suspends a saved schedule without deleting it.
// Resuming a recurring schedule computes the next future wall-clock occurrence;
// it never catches up by replaying missed runs.
func (e *Engine) SetTaskPaused(taskID string, paused bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.change(func(s *State) error {
		for i := range s.Tasks {
			task := &s.Tasks[i]
			if task.ID != taskID || !task.Enabled {
				continue
			}
			if task.Dispatching {
				return fmt.Errorf("schedule is currently being dispatched; wait for the operation result")
			}
			if task.Paused == paused {
				return nil
			}
			now := time.Now().UTC()
			if paused {
				task.Paused = true
				addTaskEvent(s, task.ID, task.Machine, "Schedule "+task.Action, "PAUSED BY USER", now)
				return nil
			}
			if task.Recurrence == "DAILY" || task.Recurrence == "WEEKLY" {
				next, err := NextScheduledOccurrence(now, task.Recurrence, task.TimeZone, task.LocalTime, task.Weekdays)
				if err != nil {
					return err
				}
				candidate := *task
				candidate.At, candidate.Paused = next, false
				if conflict := scheduleConflict(*s, candidate, task.ID); conflict != "" {
					return fmt.Errorf("cannot resume schedule because it conflicts with %s", conflict)
				}
				task.At = next
			} else if !task.At.After(now) {
				task.Enabled = false
				task.Paused = false
				task.MissedRuns++
				task.LastAttemptAt = now
				task.LastResult = "MISSED · SKIPPED WHILE PAUSED"
				task.LastError = "One-time schedule elapsed while paused; it was not replayed."
				addTaskEvent(s, task.ID, task.Machine, "Schedule "+task.Action, task.LastResult+" · "+task.LastError, now)
				return nil
			} else {
				candidate := *task
				candidate.Paused = false
				if conflict := scheduleConflict(*s, candidate, task.ID); conflict != "" {
					return fmt.Errorf("cannot resume schedule because it conflicts with %s", conflict)
				}
			}
			task.Paused = false
			addTaskEvent(s, task.ID, task.Machine, "Schedule "+task.Action, "RESUMED BY USER · NEXT RUN "+task.At.Local().Format("2006-01-02 15:04 MST"), now)
			return nil
		}
		return fmt.Errorf("active schedule not found")
	})
}

func (e *Engine) Cancel(tid string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.change(func(s *State) error {
		for i := range s.Tasks {
			if s.Tasks[i].ID == tid && s.Tasks[i].Enabled {
				if s.Tasks[i].Dispatching {
					return fmt.Errorf("schedule is currently being dispatched; wait for the operation result")
				}
				s.Tasks[i].Enabled = false
				s.Tasks[i].Paused = false
				addTaskEvent(s, tid, s.Tasks[i].Machine, "Cancel schedule", "CANCELLED BY USER", time.Now().UTC())
				return nil
			}
		}
		return fmt.Errorf("active task not found")
	})
}

// CooldownRemaining formats a non-negative provider cooldown duration.
func CooldownRemaining(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	seconds := int64((d + time.Second - 1) / time.Second)
	h := seconds / 3600
	m := (seconds % 3600) / 60
	s := seconds % 60
	if h > 0 {
		return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

// SetAutoReconnectSSH queues one user-requested SSH connection for the moment
// the provider-reported maximum-runtime cooldown expires. It does not submit a
// resume operation or generate artificial activity.
func (e *Engine) SetAutoReconnectSSH(mid string, enabled bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.change(func(s *State) error {
		i := machineIndex(s, mid)
		if i < 0 {
			return fmt.Errorf("VPS not found")
		}
		m := &s.Machines[i]
		if m.Demo {
			return fmt.Errorf("automatic SSH reconnect is available only for real InstaBox machines")
		}
		if !enabled {
			m.AutoReconnectSSH = false
			m.SSHReconnectReady = false
			addEvent(s, m.Name, "Cooldown reconnect", "CANCELLED BY USER", time.Now().UTC())
			return nil
		}
		if m.SSHAlias == "" {
			return fmt.Errorf("create an SSH alias before enabling automatic reconnect")
		}
		ai := accountIndex(s, m.Account)
		if ai < 0 || !s.Accounts[ai].Enabled || e.keys[m.Account] == "" {
			return fmt.Errorf("reconnect the owning workspace before enabling automatic SSH reconnect")
		}
		m.AutoReconnectSSH = true
		m.SSHReconnectReady = false
		result := "ONE-SHOT SSH AUTO-CONNECT ARMED FOR THE NEXT PROVIDER-ENFORCED COOLDOWN"
		if m.CooldownUntil.After(time.Now().UTC()) {
			result = "ONE-SHOT SSH CONNECTION QUEUED UNTIL PROVIDER COOLDOWN ENDS"
		}
		addEvent(s, m.Name, "Cooldown reconnect", result, time.Now().UTC())
		return nil
	})
}

const (
	// AlwaysOnMinGap is the minimum spacing between automatic resume attempts.
	AlwaysOnMinGap = 5 * time.Minute
	// AlwaysOnSettle is how long a machine must have been observed PAUSED before
	// a resume is attempted, so provider cooldown metadata can arrive first.
	AlwaysOnSettle = 2 * time.Minute
	// AlwaysOnMaxAttempts is the number of consecutive resume attempts that may
	// fail to produce a RUNNING machine before always-on disables itself.
	AlwaysOnMaxAttempts = 3
)

// SetAlwaysOn marks a real machine as one that should be resumed whenever it is
// paused and the provider's maximum-runtime cooldown is over. It never resumes
// early, never pauses/resumes to extend a run and never generates activity.
func (e *Engine) SetAlwaysOn(mid string, enabled bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.change(func(s *State) error {
		i := machineIndex(s, mid)
		if i < 0 {
			return fmt.Errorf("VPS not found")
		}
		m := &s.Machines[i]
		if m.Demo {
			return fmt.Errorf("always-on is available only for real InstaBox machines")
		}
		m.AlwaysOn, m.AlwaysOnAttempts, m.AlwaysOnLastAttempt = enabled, 0, time.Time{}
		if !enabled {
			m.AlwaysOnDryRun = false
		}
		if enabled {
			addEvent(s, m.Name, "Always-on", "ENABLED · WILL RESUME ONLY AFTER PROVIDER COOLDOWN ENDS", time.Now().UTC())
		} else {
			addEvent(s, m.Name, "Always-on", "DISABLED BY USER", time.Now().UTC())
		}
		return nil
	})
}

// SetAlwaysOnDryRun switches an always-on machine between live and dry-run
// mode. In dry-run mode the same checks run, but no Resume request is ever sent;
// the event log records what would have happened.
func (e *Engine) SetAlwaysOnDryRun(mid string, dry bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.change(func(s *State) error {
		i := machineIndex(s, mid)
		if i < 0 {
			return fmt.Errorf("VPS not found")
		}
		m := &s.Machines[i]
		if !m.AlwaysOn {
			return fmt.Errorf("mark the VPS always-on before changing dry-run mode")
		}
		m.AlwaysOnDryRun, m.AlwaysOnAttempts, m.AlwaysOnLastAttempt = dry, 0, time.Time{}
		if dry {
			addEvent(s, m.Name, "Always-on", "DRY RUN ENABLED · NO RESUME REQUESTS WILL BE SENT", time.Now().UTC())
		} else {
			addEvent(s, m.Name, "Always-on", "DRY RUN DISABLED · LIVE RESUME ACTIVE", time.Now().UTC())
		}
		return nil
	})
}

// alwaysOnDueLocked decides which always-on machines may receive one resume
// request now. Caller holds e.mu. It records the attempt and enforces the
// safeguards: provider cooldown, settle delay, spacing and an attempt cap.
func (e *Engine) alwaysOnDueLocked(now time.Time) []string {
	if e.st.AutomationPaused {
		return nil
	}
	anyDry := false
	for _, m := range e.st.Machines {
		anyDry = anyDry || (m.AlwaysOn && m.AlwaysOnDryRun)
	}
	if !e.liveWritesEnabled && !anyDry {
		return nil
	}
	var due []string
	_ = e.change(func(s *State) error {
		for i := range s.Machines {
			m := &s.Machines[i]
			if !m.AlwaysOn || m.Demo || m.Uncertain {
				continue
			}
			if m.State == "RUNNING" {
				m.AlwaysOnAttempts = 0
				continue
			}
			if m.State != "PAUSED" || m.CooldownUntil.After(now) || e.machineBusy[m.ID] || pendingForMachine(*s, m.ID) {
				continue
			}
			if ai := accountIndex(s, m.Account); ai < 0 || !s.Accounts[ai].Enabled || s.Accounts[ai].RateLimitedUntil.After(now) || e.keys[m.Account] == "" {
				continue
			}
			if !m.LastPausedAt.IsZero() && now.Sub(m.LastPausedAt) < AlwaysOnSettle {
				continue
			}
			if m.AlwaysOnDryRun {
				// Log once per pause; never counts toward the cap and never sends anything.
				if !m.AlwaysOnLastAttempt.IsZero() && (m.LastPausedAt.IsZero() || !m.AlwaysOnLastAttempt.Before(m.LastPausedAt)) {
					continue
				}
				m.AlwaysOnLastAttempt = now.UTC()
				addEvent(s, m.Name, "Always-on", "DRY RUN · PROVIDER COOLDOWN CLEAR · WOULD SEND RESUME NOW (NOTHING SENT)", now)
				continue
			}
			if !e.liveWritesEnabled {
				continue
			}
			if now.Sub(m.AlwaysOnLastAttempt) < AlwaysOnMinGap {
				continue
			}
			if m.AlwaysOnAttempts >= AlwaysOnMaxAttempts {
				m.AlwaysOn = false
				addEvent(s, m.Name, "Always-on", "DISABLED · RESUME DID NOT PRODUCE A RUNNING MACHINE AFTER "+fmt.Sprint(AlwaysOnMaxAttempts)+" ATTEMPTS", now)
				continue
			}
			m.AlwaysOnAttempts++
			m.AlwaysOnLastAttempt = now.UTC()
			addEvent(s, m.Name, "Always-on", fmt.Sprintf("PROVIDER COOLDOWN CLEAR · RESUME ATTEMPT %d/%d", m.AlwaysOnAttempts, AlwaysOnMaxAttempts), now)
			due = append(due, m.ID)
		}
		return nil
	})
	return due
}

// PendingSSHReconnects returns one-shot SSH launch requests made ready by the
// provider cooldown timer. The caller must mark each attempt as launched or failed.
func (e *Engine) PendingSSHReconnects() []Machine {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []Machine
	for _, m := range e.st.Machines {
		if m.SSHReconnectReady {
			out = append(out, m)
		}
	}
	return out
}

func (e *Engine) MarkSSHReconnectLaunched(mid string, success bool, detail string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.change(func(s *State) error {
		i := machineIndex(s, mid)
		if i < 0 {
			return fmt.Errorf("VPS not found")
		}
		m := &s.Machines[i]
		if !m.SSHReconnectReady {
			return nil
		}
		m.SSHReconnectReady = false
		result := "SSH terminal launch failed"
		if success {
			result = "ONE-SHOT SSH TERMINAL LAUNCHED AFTER PROVIDER COOLDOWN"
		}
		if detail != "" {
			result += " · " + detail
		}
		addEvent(s, m.Name, "Cooldown reconnect", result, time.Now().UTC())
		return nil
	})
}

func (e *Engine) PendingCooldownWarnings() []Machine {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []Machine
	for _, m := range e.st.Machines {
		if m.CooldownWarningPending {
			out = append(out, m)
		}
	}
	return out
}

func (e *Engine) MarkCooldownWarningDelivered(mid string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.change(func(s *State) error {
		if i := machineIndex(s, mid); i >= 0 {
			s.Machines[i].CooldownWarningPending = false
			return nil
		}
		return fmt.Errorf("machine not found")
	})
}

func (e *Engine) PendingCooldownNotifications() []Machine {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []Machine
	for _, m := range e.st.Machines {
		if m.CooldownNotificationPending {
			out = append(out, m)
		}
	}
	return out
}

func (e *Engine) MarkCooldownNotificationDelivered(mid string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.change(func(s *State) error {
		i := machineIndex(s, mid)
		if i < 0 {
			return fmt.Errorf("VPS not found")
		}
		s.Machines[i].CooldownNotificationPending = false
		return nil
	})
}

func (e *Engine) recordCooldown(mid string, until time.Time, reason string) error {
	if until.IsZero() {
		return fmt.Errorf("provider did not return a cooldown expiry or retry-after value")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.change(func(s *State) error {
		i := machineIndex(s, mid)
		if i < 0 {
			return fmt.Errorf("VPS not found")
		}
		m := &s.Machines[i]
		until = until.UTC()
		if !m.CooldownUntil.Equal(until) {
			m.CooldownNotifiedAt = time.Time{}
			m.CooldownNotificationPending = until.After(time.Now().UTC())
			m.SSHReconnectReady = false
		}
		m.CooldownUntil = until
		m.CooldownReason = reason
		addEvent(s, m.Name, "Runtime cooldown", "PROVIDER COOLDOWN UNTIL "+until.Local().Format("2006-01-02 15:04:05 MST"), time.Now().UTC())
		return nil
	})
}

// SetSSHAlias persists the user's friendly OpenSSH host alias for a provider-backed VPS.
func (e *Engine) SetSSHAlias(mid, alias string) error {
	if alias != "" {
		if err := sshconfig.ValidateAlias(alias); err != nil {
			return err
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.change(func(s *State) error {
		idx := machineIndex(s, mid)
		if idx < 0 {
			return fmt.Errorf("VPS not found")
		}
		if s.Machines[idx].Demo {
			return fmt.Errorf("SSH aliases are available only for real InstaBox machines")
		}
		s.Machines[idx].SSHAlias = alias
		if alias == "" {
			s.Machines[idx].AutoReconnectSSH = false
			s.Machines[idx].SSHReconnectReady = false
		}
		addEvent(s, s.Machines[idx].Name, "SSH alias", func() string {
			if alias == "" {
				return "SSH alias removed"
			}
			return "SSH alias set to " + alias
		}(), time.Now().UTC())
		return nil
	})
}

func (e *Engine) sshCredential(mid string) (Machine, string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	idx := machineIndex(&e.st, mid)
	if idx < 0 {
		return Machine{}, "", fmt.Errorf("VPS not found")
	}
	m := e.st.Machines[idx]
	if m.Demo {
		return Machine{}, "", fmt.Errorf("SSH aliases are available only for real InstaBox machines")
	}
	ai := accountIndex(&e.st, m.Account)
	if ai < 0 {
		return Machine{}, "", fmt.Errorf("VPS account was not found")
	}
	key := e.keys[m.Account]
	if key == "" {
		return Machine{}, "", fmt.Errorf("reconnect the VPS account before generating SSH configuration")
	}
	if !e.st.Accounts[ai].Enabled {
		return Machine{}, "", fmt.Errorf("the VPS account is disabled")
	}
	if e.st.Accounts[ai].RateLimitedUntil.After(time.Now().UTC()) {
		return Machine{}, "", fmt.Errorf("workspace API rate limit remains active until %s", e.st.Accounts[ai].RateLimitedUntil.Local().Format("15:04:05 MST"))
	}
	return m, key, nil
}

// SetDesktopDimensions persists the user's preferred provider desktop size
// with the machine record so it survives application restarts and migration.
func (e *Engine) SetDesktopDimensions(mid string, width, height int) error {
	if width < DesktopMinWidth || width > DesktopMaxWidth || height < DesktopMinHeight || height > DesktopMaxHeight {
		return fmt.Errorf("desktop dimensions must be between %d×%d and %d×%d pixels", DesktopMinWidth, DesktopMinHeight, DesktopMaxWidth, DesktopMaxHeight)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.change(func(s *State) error {
		idx := machineIndex(s, mid)
		if idx < 0 {
			return fmt.Errorf("VPS not found")
		}
		if s.Machines[idx].Demo {
			return fmt.Errorf("desktop dimensions are available only for real InstaBox machines")
		}
		s.Machines[idx].DesktopWidth, s.Machines[idx].DesktopHeight = width, height
		return nil
	})
}

func (e *Engine) desktopCredential(mid string) (Machine, string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	idx := machineIndex(&e.st, mid)
	if idx < 0 {
		return Machine{}, "", fmt.Errorf("VPS not found")
	}
	m := e.st.Machines[idx]
	if m.Demo {
		return Machine{}, "", fmt.Errorf("remote desktop is available only for real InstaBox machines")
	}
	ai := accountIndex(&e.st, m.Account)
	if ai < 0 {
		return Machine{}, "", fmt.Errorf("VPS account was not found")
	}
	key := e.keys[m.Account]
	if key == "" {
		return Machine{}, "", fmt.Errorf("reconnect the owning InstaBox workspace before opening its remote desktop")
	}
	if !e.st.Accounts[ai].Enabled {
		return Machine{}, "", fmt.Errorf("the VPS account is disabled")
	}
	if e.st.Accounts[ai].RateLimitedUntil.After(time.Now().UTC()) {
		return Machine{}, "", fmt.Errorf("workspace API rate limit remains active until %s", e.st.Accounts[ai].RateLimitedUntil.Local().Format("15:04:05 MST"))
	}
	return m, key, nil
}

// StartRemoteDesktop starts the provider-managed desktop at the requested
// dimensions and creates an interactive, short-lived stream URL. It never
// wakes, resumes or changes the lifecycle state of the VPS.
func (e *Engine) StartRemoteDesktop(mid string, width, height int) (RemoteDesktopSession, error) {
	m, key, err := e.desktopCredential(mid)
	if err != nil {
		return RemoteDesktopSession{}, err
	}
	if !strings.EqualFold(m.State, "RUNNING") || m.Uncertain {
		return RemoteDesktopSession{}, fmt.Errorf("remote desktop requires a verified RUNNING VPS; current state is %s", m.State)
	}
	if m.CooldownUntil.After(time.Now().UTC()) {
		return RemoteDesktopSession{}, fmt.Errorf("provider cooldown remains active until %s", m.CooldownUntil.Local().Format("15:04:05 MST"))
	}
	status, err := e.api.StartDesktop(key, m.ProviderID, width, height)
	if err != nil {
		e.recordAccountAPIError(m.Account, err)
		return RemoteDesktopSession{}, err
	}
	// The provider's desktop.start call is intentionally idempotent and leaves
	// an already-running desktop at its existing size. Apply the requested size
	// to the live Xvnc display on every open, then verify the actual framebuffer
	// before opening the viewer (this is also a no-op when it already matches).
	resized, resizeErr := e.api.ResizeDesktop(key, m.ProviderID, width, height)
	if resized.Reported {
		status.Width, status.Height, status.Reported = resized.Width, resized.Height, true
	}
	if resizeErr != nil {
		status.ResizeError = resizeErr.Error()
	} else {
		status.Width, status.Height, status.Reported = resized.Width, resized.Height, true
		status.ResizeApplied = true
	}
	stream, err := e.api.CreateDesktopStream(key, m.ProviderID, false, DesktopStreamTTLSeconds)
	if err != nil {
		e.recordAccountAPIError(m.Account, err)
		return RemoteDesktopSession{}, err
	}
	e.mu.Lock()
	_ = e.change(func(s *State) error {
		detail := fmt.Sprintf("INTERACTIVE DESKTOP LINK CREATED · requested %d×%d", width, height)
		if status.Reported {
			detail += fmt.Sprintf(" · actual display %d×%d", status.Width, status.Height)
		}
		if status.ResizeError != "" {
			detail += " · DISPLAY RESIZE FAILED: " + status.ResizeError
		}
		detail += " · expires " + stream.ExpiresAt.UTC().Format(time.RFC3339)
		addEvent(s, m.Name, "Remote desktop", detail, time.Now().UTC())
		return nil
	})
	e.mu.Unlock()
	return RemoteDesktopSession{Stream: stream, Status: status, RequestedWidth: width, RequestedHeight: height}, nil
}

// RefreshRemoteDesktopStream obtains a replacement 24-hour interactive link.
// It is called by the local viewer before its current bearer URL expires.
func (e *Engine) RefreshRemoteDesktopStream(mid string) (DesktopStream, error) {
	m, key, err := e.desktopCredential(mid)
	if err != nil {
		return DesktopStream{}, err
	}
	if !strings.EqualFold(m.State, "RUNNING") || m.Uncertain {
		return DesktopStream{}, fmt.Errorf("cannot renew remote-control access while the VPS is not verified RUNNING")
	}
	stream, err := e.api.CreateDesktopStream(key, m.ProviderID, false, DesktopStreamTTLSeconds)
	if err != nil {
		e.recordAccountAPIError(m.Account, err)
		return DesktopStream{}, err
	}
	return stream, nil
}

// RevokeRemoteDesktopStreams revokes all provider-issued remote desktop links
// for this VPS. It does not stop the desktop process or change VPS lifecycle state.
func (e *Engine) RevokeRemoteDesktopStreams(mid string) error {
	m, key, err := e.desktopCredential(mid)
	if err != nil {
		return err
	}
	if err := e.api.RevokeDesktopStreams(key, m.ProviderID); err != nil {
		e.recordAccountAPIError(m.Account, err)
		return err
	}
	e.mu.Lock()
	_ = e.change(func(s *State) error {
		addEvent(s, m.Name, "Remote desktop", "ALL REMOTE DESKTOP SHARING LINKS REVOKED", time.Now().UTC())
		return nil
	})
	e.mu.Unlock()
	return nil
}

func accountSSHKeyPath(accountID string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "", fmt.Errorf("could not locate the Windows user profile for SSH keys")
	}
	hash := sha256.Sum256([]byte(accountID))
	dir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", fmt.Errorf("create SSH directory: %w", err)
	}
	return filepath.Join(dir, "instabox-"+hex.EncodeToString(hash[:8])+".ed25519"), nil
}

func sshKeygenPath() (string, error) {
	if p, err := exec.LookPath("ssh-keygen"); err == nil {
		return p, nil
	}
	if windir := os.Getenv("WINDIR"); windir != "" {
		p := filepath.Join(windir, "System32", "OpenSSH", "ssh-keygen.exe")
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("Windows OpenSSH Client is not installed. Install the optional OpenSSH Client capability first")
}

func ensureSSHKeyPair(accountID string) (string, string, error) {
	privatePath, err := accountSSHKeyPath(accountID)
	if err != nil {
		return "", "", err
	}
	publicPath := privatePath + ".pub"
	privateInfo, privateErr := os.Stat(privatePath)
	publicInfo, publicErr := os.Stat(publicPath)
	if privateErr == nil && publicErr == nil && privateInfo.Size() > 0 && publicInfo.Size() > 0 {
		b, err := os.ReadFile(publicPath)
		if err != nil {
			return "", "", fmt.Errorf("read SSH public key: %w", err)
		}
		fields := strings.Fields(string(b))
		if len(fields) < 2 || fields[0] != "ssh-ed25519" {
			return "", "", fmt.Errorf("saved InstaBox SSH public key is invalid")
		}
		return privatePath, strings.TrimSpace(string(b)), nil
	}
	if privateErr == nil || publicErr == nil {
		return "", "", fmt.Errorf("SSH key pair is incomplete (%s); remove the incomplete InstaBox key pair before regenerating it", privatePath)
	}
	keygen, err := sshKeygenPath()
	if err != nil {
		return "", "", err
	}
	cmd := exec.Command(keygen, "-q", "-t", "ed25519", "-N", "", "-C", "InstaBox Control Center "+accountID, "-f", privatePath)
	if out, runErr := cmd.CombinedOutput(); runErr != nil {
		msg := strings.TrimSpace(string(out))
		if len(msg) > 800 {
			msg = msg[:800]
		}
		if msg == "" {
			return "", "", fmt.Errorf("could not generate an SSH key pair: %w", runErr)
		}
		return "", "", fmt.Errorf("could not generate an SSH key pair: %s", msg)
	}
	b, err := os.ReadFile(publicPath)
	if err != nil {
		return "", "", fmt.Errorf("read generated SSH public key: %w", err)
	}
	fields := strings.Fields(string(b))
	if len(fields) < 2 || fields[0] != "ssh-ed25519" {
		return "", "", fmt.Errorf("ssh-keygen produced an invalid public key")
	}
	return privatePath, strings.TrimSpace(string(b)), nil
}

func writeSSHMaterial(path, value string) error {
	if strings.TrimSpace(value) == "" || strings.ContainsAny(value, "\x00") {
		return fmt.Errorf("refusing to write empty or invalid SSH material")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".instabox-ssh-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpName)
		}
	}()
	if err = tmp.Chmod(0600); err == nil {
		_, err = tmp.WriteString(strings.TrimSpace(value) + "\n")
	}
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}

	// Windows Rename does not reliably replace an existing file. Move the old
	// file aside first, then restore it if promoting the new file fails.
	var previous string
	if _, statErr := os.Stat(path); statErr == nil {
		backup, createErr := os.CreateTemp(filepath.Dir(path), ".instabox-ssh-previous-*.tmp")
		if createErr != nil {
			return createErr
		}
		previous = backup.Name()
		if closeErr := backup.Close(); closeErr != nil {
			_ = os.Remove(previous)
			return closeErr
		}
		if removeErr := os.Remove(previous); removeErr != nil {
			return removeErr
		}
		if err = os.Rename(path, previous); err != nil {
			return fmt.Errorf("could not preserve existing SSH material: %w", err)
		}
	} else if !os.IsNotExist(statErr) {
		return statErr
	}
	if err = os.Rename(tmpName, path); err != nil {
		if previous != "" {
			if restoreErr := os.Rename(previous, path); restoreErr != nil {
				return fmt.Errorf("could not write SSH material (%v) or restore previous file (%v)", err, restoreErr)
			}
		}
		return err
	}
	if previous != "" {
		_ = os.Remove(previous)
	}
	ok = true
	return nil
}

func (e *Engine) issueSSHConnection(mid string) (Machine, string, SSHConnection, error) {
	m, key, err := e.sshCredential(mid)
	if err != nil {
		return Machine{}, "", SSHConnection{}, err
	}
	privatePath, publicKey, err := ensureSSHKeyPair(m.Account)
	if err != nil {
		return Machine{}, "", SSHConnection{}, err
	}
	conn, err := e.api.CreateSSHConnection(key, m.ProviderID, publicKey, id())
	if err != nil {
		e.recordAccountAPIError(m.Account, err)
		return Machine{}, "", SSHConnection{}, err
	}
	return m, privatePath, conn, nil
}

// GenerateSSHConfig obtains a provider-issued SSH certificate directly through
// the selected account API key, writes host CA trust, and manages one SSH alias.
// It never invokes or reads the global InstaBox CLI login.
func (e *Engine) GenerateSSHConfig(mid, alias, configPath string) error {
	if err := sshconfig.ValidateAlias(alias); err != nil {
		return err
	}
	m, privatePath, conn, err := e.issueSSHConnection(mid)
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	sshDir := filepath.Join(home, ".ssh")
	if configPath == "" {
		configPath = filepath.Join(sshDir, "config")
	}
	knownHostsPath := filepath.Join(sshDir, "known_hosts")
	certificatePath := privatePath + "-cert.pub"
	if err = writeSSHMaterial(certificatePath, conn.Certificate); err != nil {
		return fmt.Errorf("save SSH certificate: %w", err)
	}
	if err = sshconfig.UpsertHostCA(knownHostsPath, alias, conn.HostTrust.Principals, conn.HostTrust.PublicKey); err != nil {
		return fmt.Errorf("configure InstaBox gateway host trust: %w", err)
	}
	block, err := sshconfig.HostBlockFromConnection(alias, conn.Host, conn.Port, conn.Username, privatePath, certificatePath)
	if err != nil {
		_ = sshconfig.RemoveHostCA(knownHostsPath, alias)
		return err
	}
	previousAlias := m.SSHAlias
	if err = e.SetSSHAlias(mid, alias); err != nil {
		_ = sshconfig.RemoveHostCA(knownHostsPath, alias)
		return err
	}
	if err = sshconfig.UpsertManaged(configPath, alias, block); err != nil {
		_ = e.SetSSHAlias(mid, previousAlias)
		_ = sshconfig.RemoveHostCA(knownHostsPath, alias)
		return err
	}
	if previousAlias != "" && previousAlias != alias {
		if err = sshconfig.RemoveManaged(configPath, previousAlias); err != nil {
			return fmt.Errorf("new alias was created but previous alias cleanup failed: %w", err)
		}
		if err = sshconfig.RemoveHostCA(knownHostsPath, previousAlias); err != nil {
			return fmt.Errorf("new alias was created but previous host trust cleanup failed: %w", err)
		}
	}
	e.mu.Lock()
	_ = e.change(func(s *State) error {
		idx := machineIndex(s, mid)
		if idx < 0 {
			return nil
		}
		m := &s.Machines[idx]
		m.SSHPrivateKeyPath, m.SSHCertificatePath, m.SSHKnownHostsPath = privatePath, certificatePath, knownHostsPath
		m.SSHHost, m.SSHUsername, m.SSHPort = conn.Host, conn.Username, conn.Port
		m.SSHCertificateExpiresAt = conn.ExpiresAt
		m.SSHCertificateExpiryNotifiedAt = time.Time{}
		m.SSHAutoOff = false
		addEvent(s, m.Name, "SSH configuration", "SUCCESS · direct API certificate issued and OpenSSH alias updated", time.Now().UTC())
		return nil
	})
	e.mu.Unlock()
	return nil
}

// RefreshSSHCertificate renews the provider-issued certificate for the same
// account-scoped public key and updates gateway trust if the provider rotated it.
func (e *Engine) RefreshSSHCertificate(mid string) error {
	e.mu.Lock()
	if e.sshRefreshBusy[mid] {
		e.mu.Unlock()
		return fmt.Errorf("SSH certificate refresh is already running for this VPS")
	}
	e.sshRefreshBusy[mid] = true
	e.mu.Unlock()
	err := e.refreshSSHCertificateInternal(mid)
	now := time.Now().UTC()
	e.mu.Lock()
	delete(e.sshRefreshBusy, mid)
	if err != nil {
		e.sshRefreshRetryAt[mid] = sshRefreshRetryTime(err, now)
	} else {
		delete(e.sshRefreshRetryAt, mid)
	}
	e.mu.Unlock()
	return err
}

func sshRefreshRetryTime(err error, now time.Time) time.Time {
	retryAt := now.Add(SSHCertificateAutoRenewRetry)
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		if apiErr.RetryAfter > 0 {
			retryAt = now.Add(apiErr.RetryAfter)
		}
		if apiErr.CooldownUntil.After(retryAt) {
			retryAt = apiErr.CooldownUntil
		}
	}
	return retryAt
}

func (e *Engine) refreshSSHCertificateInternal(mid string) error {
	m, key, err := e.sshCredential(mid)
	if err != nil {
		return err
	}
	if m.SSHPrivateKeyPath == "" {
		return fmt.Errorf("generate the SSH alias first so its account-specific key pair exists")
	}
	pub, err := os.ReadFile(m.SSHPrivateKeyPath + ".pub")
	if err != nil {
		return fmt.Errorf("read account SSH public key: %w", err)
	}
	conn, err := e.api.CreateSSHConnection(key, m.ProviderID, strings.TrimSpace(string(pub)), id())
	if err != nil {
		e.recordAccountAPIError(m.Account, err)
		if ae, ok := err.(*APIError); ok && ae.Code == "machine_cooldown" {
			until := ae.CooldownUntil
			if until.IsZero() && ae.RetryAfter > 0 {
				until = time.Now().UTC().Add(ae.RetryAfter)
			}
			if !until.IsZero() {
				_ = e.recordCooldown(mid, until, "Provider maximum-runtime cooldown")
			}
		}
		return err
	}
	certPath := m.SSHCertificatePath
	if certPath == "" {
		certPath = m.SSHPrivateKeyPath + "-cert.pub"
	}
	if err = writeSSHMaterial(certPath, conn.Certificate); err != nil {
		return fmt.Errorf("save refreshed SSH certificate: %w", err)
	}
	knownHostsPath := m.SSHKnownHostsPath
	if knownHostsPath == "" {
		home, _ := os.UserHomeDir()
		knownHostsPath = filepath.Join(home, ".ssh", "known_hosts")
	}
	if err = sshconfig.UpsertHostCA(knownHostsPath, m.SSHAlias, conn.HostTrust.Principals, conn.HostTrust.PublicKey); err != nil {
		return fmt.Errorf("refresh InstaBox gateway host trust: %w", err)
	}
	if m.SSHAlias != "" {
		block, blockErr := sshconfig.HostBlockFromConnection(m.SSHAlias, conn.Host, conn.Port, conn.Username, m.SSHPrivateKeyPath, certPath)
		if blockErr != nil {
			return blockErr
		}
		configPath := sshconfig.DefaultConfigPath()
		if configPath == "" {
			return fmt.Errorf("could not determine the Windows user SSH config path")
		}
		if err = sshconfig.UpsertManaged(configPath, m.SSHAlias, block); err != nil {
			return fmt.Errorf("update OpenSSH alias after certificate refresh: %w", err)
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.change(func(s *State) error {
		idx := machineIndex(s, mid)
		if idx < 0 {
			return nil
		}
		s.Machines[idx].SSHHost = conn.Host
		s.Machines[idx].SSHPort = conn.Port
		s.Machines[idx].SSHUsername = conn.Username
		s.Machines[idx].SSHCertificateExpiresAt = conn.ExpiresAt
		s.Machines[idx].SSHCertificateExpiryNotifiedAt = time.Time{}
		s.Machines[idx].SSHCertificatePath = certPath
		s.Machines[idx].SSHKnownHostsPath = knownHostsPath
		return nil
	})
}

// refreshSSHCertificateAfterResume renews SSH credentials after a verified
// resume. A renewal failure never rolls back the already-completed VPS action.
func (e *Engine) refreshSSHCertificateAfterResume(mid string) {
	e.mu.Lock()
	i := machineIndex(&e.st, mid)
	if i < 0 || e.st.Machines[i].Demo || strings.TrimSpace(e.st.Machines[i].SSHAlias) == "" || e.sshRefreshBusy[mid] {
		e.mu.Unlock()
		return
	}
	name := e.st.Machines[i].Name
	e.mu.Unlock()
	err := e.RefreshSSHCertificate(mid)
	now := time.Now().UTC()
	e.mu.Lock()
	_ = e.change(func(s *State) error {
		idx := machineIndex(s, mid)
		if idx < 0 {
			return nil
		}
		result := "SUCCESS · SSH certificate refreshed automatically after resume; alias preserved"
		if err != nil {
			result = "FAILED · automatic SSH certificate refresh after resume: " + err.Error()
		}
		addEvent(s, name, "SSH certificate refresh", result, now)
		return nil
	})
	e.mu.Unlock()
}

// PrepareSSHAliasOffline writes the OpenSSH alias and host trust for a machine
// without contacting the provider, so it works for paused machines. The gateway
// address and port come from a machine that already has an alias, the user name
// is the provider machine ID, and the certificate is requested later, once the
// machine is running.
func (e *Engine) PrepareSSHAliasOffline(mid, alias string) error {
	if err := sshconfig.ValidateAlias(alias); err != nil {
		return err
	}
	e.mu.Lock()
	idx := machineIndex(&e.st, mid)
	if idx < 0 {
		e.mu.Unlock()
		return fmt.Errorf("VPS not found")
	}
	m := e.st.Machines[idx]
	var tmpl Machine
	var principals []string
	var hostKey string
	for _, c := range e.st.Machines {
		if !c.Demo && c.ID != mid && c.SSHAlias != "" && c.SSHHost != "" && c.SSHPort > 0 && c.SSHKnownHostsPath != "" {
			if pr, key, err := sshconfig.ReadHostCA(c.SSHKnownHostsPath, c.SSHAlias); err == nil {
				tmpl, principals, hostKey = c, pr, key
				break
			}
		}
	}
	e.mu.Unlock()
	if m.Demo || m.ProviderID == "" {
		return fmt.Errorf("SSH aliases are available only for real InstaBox machines")
	}
	if tmpl.ID == "" {
		return fmt.Errorf("no machine has a configured gateway yet; the alias is created when a machine first runs")
	}
	privatePath, _, err := ensureSSHKeyPair(m.Account)
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	configPath := filepath.Join(home, ".ssh", "config")
	knownHosts := tmpl.SSHKnownHostsPath
	certPath := privatePath + "-cert.pub"
	block, err := sshconfig.HostBlockFromConnection(alias, tmpl.SSHHost, tmpl.SSHPort, m.ProviderID, privatePath, certPath)
	if err != nil {
		return err
	}
	if err = sshconfig.UpsertHostCA(knownHosts, alias, principals, hostKey); err != nil {
		return err
	}
	if err = e.SetSSHAlias(mid, alias); err != nil {
		_ = sshconfig.RemoveHostCA(knownHosts, alias)
		return err
	}
	if err = sshconfig.UpsertManaged(configPath, alias, block); err != nil {
		_ = e.SetSSHAlias(mid, "")
		_ = sshconfig.RemoveHostCA(knownHosts, alias)
		return err
	}
	e.mu.Lock()
	_ = e.change(func(s *State) error {
		if i := machineIndex(s, mid); i >= 0 {
			x := &s.Machines[i]
			x.SSHPrivateKeyPath, x.SSHCertificatePath, x.SSHKnownHostsPath = privatePath, certPath, knownHosts
			x.SSHHost, x.SSHUsername, x.SSHPort = tmpl.SSHHost, m.ProviderID, tmpl.SSHPort
			x.SSHAutoOff = false
			addEvent(s, x.Name, "SSH configuration", "SUCCESS · alias prepared locally with no provider request; its certificate is issued automatically once the machine is running", time.Now().UTC())
		}
		return nil
	})
	e.mu.Unlock()
	return nil
}

func (e *Engine) autoPrepareSSHAlias(mid, alias string) {
	defer e.wg.Done()
	err := e.PrepareSSHAliasOffline(mid, alias)
	now := time.Now().UTC()
	e.mu.Lock()
	delete(e.sshRefreshBusy, mid)
	if err != nil {
		e.sshRefreshRetryAt[mid] = now.Add(time.Hour)
		_ = e.change(func(s *State) error {
			if i := machineIndex(s, mid); i >= 0 {
				addEvent(s, s.Machines[i].Name, "SSH alias auto-setup", "FAILED · retry in 1 hour · "+err.Error(), now)
			}
			return nil
		})
	}
	e.mu.Unlock()
}

// autoProvisionSSHAlias creates the OpenSSH alias (named after the machine) and
// its certificate without any user action. Failures are retried later.
// autoSSHRetryTime backs off for an hour when the machine is not running, so a
// provider that refuses certificates for paused machines is not hammered.
// The caller holds e.mu.
func (e *Engine) autoSSHRetryTime(mid string, err error, now time.Time) time.Time {
	at := sshRefreshRetryTime(err, now)
	if i := machineIndex(&e.st, mid); i >= 0 && !strings.EqualFold(e.st.Machines[i].State, "RUNNING") {
		if slow := now.Add(time.Hour); slow.After(at) {
			at = slow
		}
	}
	return at
}

func (e *Engine) autoProvisionSSHAlias(mid, alias string) {
	defer e.wg.Done()
	err := e.GenerateSSHConfig(mid, alias, "")
	now := time.Now().UTC()
	e.mu.Lock()
	delete(e.sshRefreshBusy, mid)
	if err != nil {
		e.sshRefreshRetryAt[mid] = e.autoSSHRetryTime(mid, err, now)
		_ = e.change(func(s *State) error {
			if idx := machineIndex(s, mid); idx >= 0 {
				addEvent(s, s.Machines[idx].Name, "SSH alias auto-setup", "FAILED · retry scheduled · "+err.Error(), now)
			}
			return nil
		})
	}
	e.mu.Unlock()
}

func (e *Engine) autoRefreshSSHCertificate(mid string) {
	defer e.wg.Done()
	err := e.refreshSSHCertificateInternal(mid)
	now := time.Now().UTC()
	e.mu.Lock()
	delete(e.sshRefreshBusy, mid)
	if err != nil {
		e.sshRefreshRetryAt[mid] = e.autoSSHRetryTime(mid, err, now)
	} else {
		delete(e.sshRefreshRetryAt, mid)
	}
	_ = e.change(func(s *State) error {
		idx := machineIndex(s, mid)
		if idx < 0 {
			return nil
		}
		if err != nil {
			addEvent(s, s.Machines[idx].Name, "SSH certificate auto-renewal", "FAILED · retry scheduled · "+err.Error(), now)
		} else {
			addEvent(s, s.Machines[idx].Name, "SSH certificate auto-renewal", "SUCCESS · renewed before expiry · existing SSH alias preserved", now)
		}
		return nil
	})
	e.mu.Unlock()
}

func (e *Engine) RemoveSSHConfig(mid, configPath string) error {
	e.mu.Lock()
	idx := machineIndex(&e.st, mid)
	if idx < 0 {
		e.mu.Unlock()
		return fmt.Errorf("VPS not found")
	}
	alias := e.st.Machines[idx].SSHAlias
	e.mu.Unlock()
	if alias == "" {
		return nil
	}
	if configPath == "" {
		configPath = sshconfig.DefaultConfigPath()
	}
	if err := e.SetSSHAlias(mid, ""); err != nil {
		return err
	}
	e.mu.Lock()
	_ = e.change(func(s *State) error {
		if i := machineIndex(s, mid); i >= 0 {
			s.Machines[i].SSHAutoOff = true // user removed it; do not recreate automatically
		}
		return nil
	})
	e.mu.Unlock()
	if err := sshconfig.RemoveManaged(configPath, alias); err != nil {
		_ = e.SetSSHAlias(mid, alias)
		return err
	}
	e.mu.Lock()
	knownHosts := ""
	if idx := machineIndex(&e.st, mid); idx >= 0 {
		knownHosts = e.st.Machines[idx].SSHKnownHostsPath
	}
	e.mu.Unlock()
	if knownHosts == "" {
		if home, err := os.UserHomeDir(); err == nil {
			knownHosts = filepath.Join(home, ".ssh", "known_hosts")
		}
	}
	if knownHosts != "" {
		if err := sshconfig.RemoveHostCA(knownHosts, alias); err != nil {
			return err
		}
	}
	e.mu.Lock()
	_ = e.change(func(s *State) error {
		if idx := machineIndex(s, mid); idx >= 0 {
			s.Machines[idx].SSHHost = ""
			s.Machines[idx].SSHPort = 0
			s.Machines[idx].SSHUsername = ""
			s.Machines[idx].SSHCertificateExpiresAt = time.Time{}
		}
		return nil
	})
	e.mu.Unlock()
	return nil
}

// FetchUsage requests workspace usage with that workspace's own API key.
func (e *Engine) FetchUsage(accountID string) (json.RawMessage, error) {
	e.mu.Lock()
	ai := accountIndex(&e.st, accountID)
	if ai < 0 {
		e.mu.Unlock()
		return nil, fmt.Errorf("account not found")
	}
	if !e.st.Accounts[ai].Enabled {
		e.mu.Unlock()
		return nil, fmt.Errorf("account is disabled")
	}
	key := e.keys[accountID]
	if e.st.Accounts[ai].RateLimitedUntil.After(time.Now().UTC()) {
		until := e.st.Accounts[ai].RateLimitedUntil.Local().Format("15:04:05 MST")
		e.mu.Unlock()
		return nil, fmt.Errorf("workspace API rate limit remains active until %s", until)
	}
	e.mu.Unlock()
	if key == "" {
		return nil, fmt.Errorf("reconnect this workspace before requesting usage")
	}
	data, err := e.api.Usage(key)
	if err != nil {
		e.recordAccountAPIError(accountID, err)
	}
	return data, err
}

// FetchMetrics uses the selected machine's owning workspace credential. It
// performs a read-only provider metrics request and never wakes paused machines.
func (e *Engine) FetchMetrics(mid string, since time.Time) (json.RawMessage, error) {
	return e.FetchMetricsContext(context.Background(), mid, since)
}

// FetchMetricsContext supports cancellation when the user leaves the visible
// Metrics monitor. It remains a read-only request and never wakes a paused VPS.
func (e *Engine) FetchMetricsContext(ctx context.Context, mid string, since time.Time) (json.RawMessage, error) {
	e.mu.Lock()
	idx := machineIndex(&e.st, mid)
	if idx < 0 {
		e.mu.Unlock()
		return nil, fmt.Errorf("VPS not found")
	}
	m := e.st.Machines[idx]
	ai := accountIndex(&e.st, m.Account)
	if ai < 0 {
		e.mu.Unlock()
		return nil, fmt.Errorf("VPS account was not found")
	}
	if !e.st.Accounts[ai].Enabled {
		e.mu.Unlock()
		return nil, fmt.Errorf("VPS account is disabled")
	}
	key := e.keys[m.Account]
	providerID := m.ProviderID
	e.mu.Unlock()
	if key == "" {
		return nil, fmt.Errorf("reconnect the VPS account before requesting metrics")
	}
	return e.api.MetricsContext(ctx, key, providerID, since)
}

func (e *Engine) SetLight(v bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.change(func(s *State) error { s.Light = v; return nil })
}
func (e *Engine) SetPoll(v int) error {
	if v < 5 || v > 120 {
		return fmt.Errorf("polling interval must be between 5 and 120 seconds")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.change(func(s *State) error { s.Poll = v; return nil })
}
func (e *Engine) Toggle(aid string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.change(func(s *State) error {
		i := accountIndex(s, aid)
		if i < 0 {
			return fmt.Errorf("account not found")
		}
		s.Accounts[i].Enabled = !s.Accounts[i].Enabled
		if s.Accounts[i].Enabled {
			s.Accounts[i].Next = time.Now().UTC()
			s.Accounts[i].Health = "Reconnecting"
		} else {
			s.Accounts[i].Health = "Disabled"
		}
		for j := range s.Machines {
			if s.Machines[j].Account == aid {
				s.Machines[j].Uncertain = true
				if s.Accounts[i].Enabled {
					s.Machines[j].Health = "Reconnecting"
				} else {
					s.Machines[j].Health = "Account disabled"
				}
			}
		}
		return nil
	})
}
func (e *Engine) RenameAccount(aid, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("account name is required")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.change(func(s *State) error {
		i := accountIndex(s, aid)
		if i < 0 {
			return fmt.Errorf("account not found")
		}
		s.Accounts[i].Name = name
		addEvent(s, name, "Rename account", "UPDATED", time.Now().UTC())
		return nil
	})
}
func (e *Engine) RemoveAccount(aid string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.busy[aid] {
		return fmt.Errorf("account sync is in progress; try again after it completes")
	}
	for _, op := range e.st.Operations {
		if op.AccountID == aid && activeOperation(op.State) {
			return fmt.Errorf("account has a pending operation; reconcile it before removal")
		}
	}
	err := e.change(func(s *State) error {
		i := accountIndex(s, aid)
		if i < 0 {
			return fmt.Errorf("account not found")
		}
		name := s.Accounts[i].Name
		s.Accounts = append(s.Accounts[:i], s.Accounts[i+1:]...)
		for j := range s.Machines {
			if s.Machines[j].Account == aid {
				s.Machines[j].Health = "Account removed · history retained"
				s.Machines[j].Uncertain = true
			}
		}
		addEvent(s, name, "Remove account", "ACCOUNT REMOVED; MACHINE HISTORY RETAINED", time.Now().UTC())
		return nil
	})
	if err != nil {
		return err
	}
	delete(e.keys, aid)
	if cs, ok := e.store.(CredentialStore); ok {
		return cs.DeleteCredential(aid)
	}
	return nil
}

func (e *Engine) Connect(name, key string) error {
	name, key = strings.TrimSpace(name), strings.TrimSpace(key)
	if name == "" || key == "" {
		return fmt.Errorf("account label and API key are required")
	}
	identity, err := e.api.Identity(key)
	if err != nil {
		return err
	}
	machines, err := e.api.Inventory(key)
	if err != nil {
		return err
	}
	aid := keyID(key)
	if cs, ok := e.store.(CredentialStore); ok {
		if err := cs.SaveCredential(aid, key); err != nil {
			return fmt.Errorf("Windows Credential Manager could not save the API key: %w", err)
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		if cs, ok := e.store.(CredentialStore); ok {
			_ = cs.DeleteCredential(aid)
		}
		return fmt.Errorf("application is closing")
	}
	err = e.change(func(s *State) error {
		i := accountIndex(s, aid)
		if i < 0 {
			s.Accounts = append(s.Accounts, Account{ID: aid, Name: name, Workspace: identity, Enabled: true})
		} else {
			s.Accounts[i].Name = name
			s.Accounts[i].Workspace = identity
			s.Accounts[i].Enabled = true
		}
		applyInventory(s, aid, machines, time.Now().UTC())
		return nil
	})
	if err == nil {
		e.keys[aid] = key
		for _, m := range e.st.Machines {
			if m.Account == aid {
				e.resetRuntimeAnchorLocked(m.ID, time.Now().UTC())
			}
		}
	} else if cs, ok := e.store.(CredentialStore); ok {
		_ = cs.DeleteCredential(aid)
	}
	return err
}
func (e *Engine) ReplaceAccountKey(aid, key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return fmt.Errorf("new API key is required")
	}
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return fmt.Errorf("application is closing")
	}
	ai := accountIndex(&e.st, aid)
	if ai < 0 {
		e.mu.Unlock()
		return fmt.Errorf("account not found")
	}
	if e.st.Accounts[ai].Demo {
		e.mu.Unlock()
		return fmt.Errorf("demo accounts cannot replace API credentials")
	}
	if e.busy[aid] {
		e.mu.Unlock()
		return fmt.Errorf("account synchronization is in progress")
	}
	for _, op := range e.st.Operations {
		if op.AccountID == aid && activeOperation(op.State) {
			e.mu.Unlock()
			return fmt.Errorf("reconcile pending operations before replacing this key")
		}
	}
	e.busy[aid] = true
	e.wg.Add(1)
	workspace := e.st.Accounts[ai].Workspace
	oldKey := e.keys[aid]
	e.mu.Unlock()
	defer func() { e.mu.Lock(); delete(e.busy, aid); e.mu.Unlock(); e.wg.Done() }()
	identity, err := e.api.Identity(key)
	if err != nil {
		return err
	}
	if workspace != "" && identity != workspace {
		return fmt.Errorf("new API key belongs to a different workspace; add it as a separate account instead")
	}
	machines, err := e.api.Inventory(key)
	if err != nil {
		return err
	}
	cs, hasCredentials := e.store.(CredentialStore)
	if hasCredentials {
		if err = cs.SaveCredential(aid, key); err != nil {
			return fmt.Errorf("Windows Credential Manager could not replace the API key: %w", err)
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		if hasCredentials {
			if oldKey != "" {
				_ = cs.SaveCredential(aid, oldKey)
			} else {
				_ = cs.DeleteCredential(aid)
			}
		}
		return fmt.Errorf("application is closing")
	}
	err = e.change(func(s *State) error {
		ai := accountIndex(s, aid)
		if ai < 0 {
			return fmt.Errorf("account not found")
		}
		s.Accounts[ai].Workspace = identity
		s.Accounts[ai].Enabled = true
		applyInventory(s, aid, machines, time.Now().UTC())
		addEvent(s, s.Accounts[ai].Name, "Replace API key", "VALIDATED AND UPDATED", time.Now().UTC())
		return nil
	})
	if err != nil {
		if hasCredentials {
			if oldKey != "" {
				_ = cs.SaveCredential(aid, oldKey)
			} else {
				_ = cs.DeleteCredential(aid)
			}
		}
		return err
	}
	e.keys[aid] = key
	for _, m := range e.st.Machines {
		if m.Account == aid {
			e.resetRuntimeAnchorLocked(m.ID, time.Now().UTC())
		}
	}
	return nil
}

func isWorkspaceRateLimitError(err error) bool {
	var ae *APIError
	return errors.As(err, &ae) && ae.Status == 429 && ae.Code != "machine_cooldown"
}

func (e *Engine) recordAccountAPIError(accountID string, err error) {
	var ae *APIError
	if !errors.As(err, &ae) || ae.Status != 429 || ae.Code == "machine_cooldown" {
		return
	}
	now := time.Now().UTC()
	delay := ae.RetryAfter
	if delay <= 0 {
		e.mu.Lock()
		failures := 1
		if i := accountIndex(&e.st, accountID); i >= 0 {
			failures = e.st.Accounts[i].Failures + 1
		}
		e.mu.Unlock()
		delay = 15 * time.Second
		for n := 1; n < failures && delay < 120*time.Second; n++ {
			delay *= 2
		}
		if delay > 120*time.Second {
			delay = 120 * time.Second
		}
		var b [1]byte
		if _, randomErr := rand.Read(b[:]); randomErr == nil {
			delay += time.Duration(b[0]%4) * time.Second
		}
	}
	until := now.Add(delay)
	e.mu.Lock()
	defer e.mu.Unlock()
	_ = e.change(func(s *State) error {
		if i := accountIndex(s, accountID); i >= 0 {
			a := &s.Accounts[i]
			if until.After(a.RateLimitedUntil) {
				a.RateLimitedUntil = until
			}
			a.RateLimitReason = "HTTP 429 · provider rate limit"
			if a.Next.Before(a.RateLimitedUntil) {
				a.Next = a.RateLimitedUntil
			}
			a.Health = "Rate limited until " + a.RateLimitedUntil.Local().Format("15:04:05 MST")
			addEvent(s, a.Name, "API rate limit", "THROTTLED UNTIL "+a.RateLimitedUntil.Local().Format("2006-01-02 15:04:05 MST"), now)
		}
		return nil
	})
}

func (e *Engine) RefreshAccount(aid string) error {
	e.mu.Lock()
	key := e.keys[aid]
	if key == "" {
		e.mu.Unlock()
		return fmt.Errorf("reconnect account to refresh")
	}
	if ai := accountIndex(&e.st, aid); ai >= 0 && e.st.Accounts[ai].RateLimitedUntil.After(time.Now().UTC()) {
		until := e.st.Accounts[ai].RateLimitedUntil.Local().Format("15:04:05 MST")
		e.mu.Unlock()
		return fmt.Errorf("workspace is rate-limited until %s", until)
	}
	if e.busy[aid] {
		e.mu.Unlock()
		return fmt.Errorf("account refresh already running")
	}
	e.busy[aid] = true
	e.wg.Add(1)
	go e.poll(aid, key)
	e.mu.Unlock()
	return nil
}
func applyInventory(s *State, aid string, ms []RemoteMachine, now time.Time) {
	seen := map[string]bool{}
	for _, r := range ms {
		mid := aid + "/" + r.ID
		seen[mid] = true
		idx := machineIndex(s, mid)
		if idx < 0 {
			s.Machines = append(s.Machines, Machine{ID: mid, ProviderID: r.ID, Account: aid, Uncertain: true})
			idx = len(s.Machines) - 1
		}
		m := &s.Machines[idx]
		m.ProviderID, m.Name, m.Template, m.Region = r.ID, r.Name, r.Template.ID, r.Region
		m.VCPUs, m.MemoryMiB = r.Spec.VCPUs, r.Spec.MemMiB
		m.DiskGiB, m.OperationID, m.RuntimeReady = r.Spec.PersistentDiskGiB+r.Spec.RootDiskGiB, r.OperationID, r.Runtime.Ready
		m.ProviderState = r.State
		if cooldown := r.ProviderCooldownUntil(); !cooldown.IsZero() {
			cooldown = cooldown.UTC()
			if !m.CooldownUntil.Equal(cooldown) {
				m.CooldownNotifiedAt = time.Time{}
				m.CooldownWarningNotifiedAt = time.Time{}
				m.CooldownWarningPending = false
				m.CooldownNotificationPending = cooldown.After(now)
				m.SSHReconnectReady = false
				if cooldown.After(now) {
					addEvent(s, m.Name, "Runtime cooldown", "PROVIDER MAXIMUM-RUNTIME COOLDOWN STARTED · UNTIL "+cooldown.Local().Format("2006-01-02 15:04:05 MST"), now)
				}
			}
			m.CooldownUntil = cooldown
			m.CooldownReason = "Provider-reported maximum-runtime cooldown"
		}
		if minutes := r.ProviderMaxRunMinutes(); minutes > 0 {
			m.MaxRunMinutes = minutes
		}
		if started := r.ProviderRunStartedAt(); !started.IsZero() {
			m.RunStartedAt = started.UTC()
		}
		if m.CreatedAt.IsZero() {
			m.CreatedAt = r.CreatedAt
		}
		ObserveRemote(m, r, now)
		m.Health = "Connected"
	}
	pruneMachines(s, aid, seen, now)
	if i := accountIndex(s, aid); i >= 0 {
		s.Accounts[i].Health = "Connected"
		s.Accounts[i].LastSync = now
		s.Accounts[i].Failures = 0
		s.Accounts[i].RateLimitedUntil = time.Time{}
		s.Accounts[i].RateLimitReason = ""
		s.Accounts[i].Next = now.Add(time.Duration(s.Poll) * time.Second)
	}
}

// pruneMachines makes the machine list match what actually exists. After a
// successful inventory sync for account aid it drops machines that the provider
// no longer reports for that account, and machines that belong to an account
// that has been removed. A machine with an unfinished operation is kept (marked
// uncertain) so the operation can still be reconciled. Demo machines are never
// touched. Schedules for dropped machines are removed with them.
func pruneMachines(s *State, aid string, seen map[string]bool, now time.Time) {
	dropped := map[string]bool{}
	kept := s.Machines[:0:0]
	for _, m := range s.Machines {
		gone := !m.Demo && ((m.Account == aid && !seen[m.ID]) || accountIndex(s, m.Account) < 0)
		if !gone {
			kept = append(kept, m)
			continue
		}
		if pendingForMachine(*s, m.ID) {
			m.Uncertain = true
			m.Health = "Not present in latest complete inventory"
			kept = append(kept, m)
			continue
		}
		dropped[m.ID] = true
		reason := "REMOVED · NO LONGER IN PROVIDER INVENTORY"
		if accountIndex(s, m.Account) < 0 {
			reason = "REMOVED · WORKSPACE NO LONGER CONNECTED"
		}
		addEvent(s, m.Name, "Inventory sync", reason, now)
	}
	if len(dropped) == 0 {
		return
	}
	s.Machines = kept
	tasks := s.Tasks[:0:0]
	for _, t := range s.Tasks {
		if !t.Demo && dropped[t.Machine] {
			continue
		}
		tasks = append(tasks, t)
	}
	s.Tasks = tasks
}

// ClearEvents deletes the whole activity log from the database.
func (e *Engine) ClearEvents() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.change(func(s *State) error {
		s.Events = nil
		return nil
	})
}

func (e *Engine) poll(aid, key string) {
	defer e.wg.Done()
	e.mu.Lock()
	sem := e.accountSemaphoreLocked(aid)
	e.mu.Unlock()
	select {
	case sem <- struct{}{}:
	case <-e.stop:
		e.mu.Lock()
		delete(e.busy, aid)
		e.mu.Unlock()
		return
	}
	machines, err := e.api.Inventory(key)
	<-sem
	e.mu.Lock()
	delete(e.busy, aid)
	now := time.Now().UTC()
	var resumedWithAliases []string
	if err == nil {
		if ai := accountIndex(&e.st, aid); ai >= 0 && e.st.Accounts[ai].Enabled {
			for _, remote := range machines {
				mid := aid + "/" + remote.ID
				if idx := machineIndex(&e.st, mid); idx >= 0 {
					previous := e.st.Machines[idx]
					if !previous.Demo && previous.SSHAlias != "" && Normalize(previous.State) == "PAUSED" && Normalize(remote.State) == "RUNNING" {
						resumedWithAliases = append(resumedWithAliases, mid)
					}
				}
			}
		}
	}
	saveErr := e.change(func(s *State) error {
		ai := accountIndex(s, aid)
		if ai < 0 {
			return nil
		}
		if !s.Accounts[ai].Enabled {
			return nil
		}
		if err == nil {
			applyInventory(s, aid, machines, now)
			addEvent(s, s.Accounts[ai].Name, "Inventory sync", fmt.Sprintf("SUCCESS · %d VPS", len(machines)), now)
			return nil
		}
		a := &s.Accounts[ai]
		a.Failures++
		delay := time.Duration(15) * time.Second
		for j := 1; j < a.Failures && delay < 120*time.Second; j++ {
			delay *= 2
		}
		if delay > 120*time.Second {
			delay = 120 * time.Second
		}
		if delay < 120*time.Second {
			var jitter [1]byte
			if _, rerr := rand.Read(jitter[:]); rerr == nil {
				delay += time.Duration(jitter[0]%4) * time.Second
			}
			if delay > 120*time.Second {
				delay = 120 * time.Second
			}
		}
		if retry := Backoff(err); retry > delay {
			delay = retry
		}
		a.Next = now.Add(delay)
		var apiErr *APIError
		if errors.As(err, &apiErr) && apiErr.Status == 429 && apiErr.Code != "machine_cooldown" {
			a.RateLimitedUntil = a.Next
			a.RateLimitReason = "HTTP 429 · provider rate limit"
			a.Health = "Rate limited until " + a.RateLimitedUntil.Local().Format("15:04:05 MST")
		} else {
			a.Health = err.Error()
		}
		for i := range s.Machines {
			m := &s.Machines[i]
			if m.Account == aid {
				m.Uncertain = true
				m.Health = "API unavailable · last state retained"
			}
		}
		addEvent(s, a.Name, "Inventory sync", "FAILED · "+err.Error(), now)
		return nil
	})
	e.mu.Unlock()

	// A resume can also happen in the InstaBox dashboard or CLI, outside this
	// app's operation queue. Detect PAUSED -> RUNNING during sync and refresh
	// any configured SSH aliases in that case too.
	if err == nil && saveErr == nil {
		for _, mid := range resumedWithAliases {
			e.refreshSSHCertificateAfterResume(mid)
		}
	}
}

func (e *Engine) Tick(now time.Time) {
	type scheduledAction struct{ taskID, machineID, action string }
	var dueLive []scheduledAction
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return
	}
	alwaysOnDue := e.alwaysOnDueLocked(now)
	due := false
	for _, m := range e.st.Machines {
		if m.Demo && now.Sub(m.Seen) >= time.Duration(e.st.Poll)*time.Second {
			if i := accountIndex(&e.st, m.Account); i >= 0 && e.st.Accounts[i].Enabled {
				due = true
			}
		}
		if !m.Demo && !m.Uncertain && !m.Seen.IsZero() && now.Sub(m.Seen) > 45*time.Second {
			due = true
		}
	}
	cooldownDue := false
	cooldownWarningDue := false
	warningWindow := time.Duration(e.st.Notifications.WarningMinutes) * time.Minute
	for _, m := range e.st.Machines {
		if !m.CooldownUntil.IsZero() && !now.Before(m.CooldownUntil) && m.CooldownNotifiedAt.IsZero() {
			cooldownDue = true
		}
		if warningWindow > 0 && m.CooldownUntil.After(now) && m.CooldownUntil.Sub(now) <= warningWindow && m.CooldownWarningNotifiedAt.IsZero() {
			cooldownWarningDue = true
		}
	}
	if !e.st.AutomationPaused {
		for _, t := range e.st.Tasks {
			if t.Enabled && !t.Paused && !t.Dispatching && !now.Before(t.At) {
				due = true
			}
		}
	}
	if cooldownDue || cooldownWarningDue {
		due = true
	}
	if due {
		_ = e.change(func(s *State) error {
			for i := range s.Machines {
				m := &s.Machines[i]
				warning := time.Duration(s.Notifications.WarningMinutes) * time.Minute
				if warning > 0 && m.CooldownUntil.After(now) && m.CooldownUntil.Sub(now) <= warning && m.CooldownWarningNotifiedAt.IsZero() {
					m.CooldownWarningNotifiedAt = now.UTC()
					m.CooldownWarningPending = true
					addEvent(s, m.Name, "Runtime cooldown", "COOLDOWN EXPIRY WARNING · "+m.CooldownUntil.Local().Format("2006-01-02 15:04:05 MST"), now)
				}
				if !m.CooldownUntil.IsZero() && !now.Before(m.CooldownUntil) && m.CooldownNotifiedAt.IsZero() {
					m.CooldownNotifiedAt = now.UTC()
					m.CooldownNotificationPending = true
					addEvent(s, m.Name, "Runtime cooldown", "PROVIDER COOLDOWN ENDED · NORMAL CONNECTIONS MAY BE RETRIED", now)
					if m.AutoReconnectSSH && m.SSHAlias != "" {
						m.AutoReconnectSSH = false
						m.SSHReconnectReady = true
						addEvent(s, m.Name, "Cooldown reconnect", "ONE-SHOT SSH CONNECTION READY", now)
					}
				}
				if m.Demo && now.Sub(m.Seen) >= time.Duration(s.Poll)*time.Second {
					if ai := accountIndex(s, m.Account); ai >= 0 && s.Accounts[ai].Enabled {
						Observe(m, m.State, now)
					}
				}
				if !m.Demo && !m.Uncertain && !m.Seen.IsZero() && now.Sub(m.Seen) > 45*time.Second {
					if ai := accountIndex(s, m.Account); ai >= 0 && s.Accounts[ai].Enabled {
						m.Uncertain = true
						m.Health = "STALE · last verified state older than 45 seconds"
						addEvent(s, m.Name, "Monitoring", "STALE · last verified state older than 45 seconds", now)
					}
				}
			}
			for i := range s.Tasks {
				t := &s.Tasks[i]
				if !t.Enabled || t.Paused || t.Dispatching || now.Before(t.At) || s.AutomationPaused {
					continue
				}
				dueAt := t.At
				if t.Recurrence == "DAILY" || t.Recurrence == "WEEKLY" {
					next, nextErr := NextScheduledOccurrence(now, t.Recurrence, t.TimeZone, t.LocalTime, t.Weekdays)
					if nextErr != nil {
						t.Enabled = false
						t.LastAttemptAt, t.LastResult, t.LastError = now.UTC(), "FAILED · INVALID NEXT RUN", nextErr.Error()
						addTaskEvent(s, t.ID, t.Machine, t.Action, t.LastResult+" · "+nextErr.Error(), now)
						continue
					}
					t.At = next
				}
				if now.Sub(dueAt) > 30*time.Second {
					if t.Recurrence == "" || strings.EqualFold(t.Recurrence, "ONCE") {
						t.Enabled = false
					}
					t.MissedRuns++
					t.LastAttemptAt, t.LastResult, t.LastError = now.UTC(), "MISSED · SKIPPED", "The application was not available within the 30-second dispatch grace period. No catch-up action was sent."
					addTaskEvent(s, t.ID, t.Machine, t.Action, t.LastResult+" · NEXT RUN "+t.At.Local().Format("2006-01-02 15:04"), now)
					continue
				}
				m, ok := Find(*s, t.Machine)
				if !ok {
					if t.Recurrence == "" || strings.EqualFold(t.Recurrence, "ONCE") {
						t.Enabled = false
					}
					t.LastAttemptAt, t.LastResult, t.LastError = now.UTC(), "FAILED · MACHINE NOT FOUND", "The scheduled VPS is no longer present in the provider inventory."
					addTaskEvent(s, t.ID, t.Machine, t.Action, t.LastResult, now)
					continue
				}
				if !m.Demo && !e.liveWritesEnabled {
					if t.Recurrence == "" || strings.EqualFold(t.Recurrence, "ONCE") {
						t.Enabled = false
					}
					t.LastAttemptAt, t.LastResult, t.LastError = now.UTC(), "SKIPPED · LIVE WRITES WERE NOT ENABLED FOR THIS SESSION", "Live lifecycle writes were not authorized for this session. No request was sent."
					addTaskEvent(s, t.ID, m.Name, t.Action, t.LastResult, now)
					continue
				}
				if m.Demo {
					err := act(s, t.Machine, t.Action, now)
					t.Runs++
					t.LastAttemptAt, t.LastRunAt = now.UTC(), now.UTC()
					if t.Recurrence == "" || strings.EqualFold(t.Recurrence, "ONCE") {
						t.Enabled = false
					}
					if err != nil {
						t.LastResult, t.LastError = "FAILED", err.Error()
						addTaskEvent(s, t.ID, m.Name, t.Action, "FAILED · "+err.Error(), now)
					} else {
						t.LastResult, t.LastError = "SUCCEEDED", ""
						addTaskEvent(s, t.ID, m.Name, t.Action, "SUCCEEDED · DEMO VERIFIED", now)
					}
				} else {
					t.Dispatching = true
					dueLive = append(dueLive, scheduledAction{taskID: t.ID, machineID: t.Machine, action: t.Action})
					addTaskEvent(s, t.ID, m.Name, t.Action, "SCHEDULE DUE · DISPATCH VALIDATION PENDING", now)
				}
			}
			return nil
		})
		for _, m := range e.st.Machines {
			if m.Demo {
				e.resetRuntimeAnchorLocked(m.ID, now)
			}
		}
	}
	// Retry deferred startup reconciliation after a workspace rate limit expires or
	// after the user reconnects its credential. This path is read-only and never submits a lifecycle command.
	for _, op := range e.st.Operations {
		deferredPending := op.State == "WAITING_FOR_PROVIDER" && now.Sub(op.UpdatedAt) >= 30*time.Second
		if (op.State != "INTERRUPTED" && !deferredPending) || e.machineBusy[op.MachineID] {
			continue
		}
		key := e.keys[op.AccountID]
		ai := accountIndex(&e.st, op.AccountID)
		if key == "" || ai < 0 || !e.st.Accounts[ai].Enabled || e.st.Accounts[ai].RateLimitedUntil.After(now) {
			continue
		}
		e.machineBusy[op.MachineID] = true
		if err := e.change(func(s *State) error {
			for i := range s.Operations {
				if s.Operations[i].ID == op.ID {
					s.Operations[i].State = "RECONCILING"
					s.Operations[i].Error = "Deferred read-only provider reconciliation resumed; no lifecycle request will be sent."
					s.Operations[i].UpdatedAt = now.UTC()
				}
			}
			return nil
		}); err != nil {
			delete(e.machineBusy, op.MachineID)
			continue
		}
		e.launchReconciliationLocked(op.ID, key, op.AccountID)
	}
	for _, a := range e.st.Accounts {
		if !a.Demo && a.Enabled && !a.RateLimitedUntil.After(now) && !e.busy[a.ID] && e.keys[a.ID] != "" && !now.Before(a.Next) {
			e.busy[a.ID] = true
			e.wg.Add(1)
			go e.poll(a.ID, e.keys[a.ID])
		}
	}
	// Keep existing OpenSSH aliases usable by renewing their provider-issued
	// certificates shortly before expiry. This is credential-only: it never
	// starts, resumes, pauses or otherwise changes VPS lifecycle state.
	var autoSSHRefresh []string
	type provision struct{ mid, alias string }
	var autoProvision []provision
	taken := map[string]bool{}
	for _, m := range e.st.Machines {
		if m.SSHAlias != "" {
			taken[strings.ToLower(m.SSHAlias)] = true
		}
	}
	// Paused machines cannot be given a certificate by the provider, but their
	// local alias needs nothing from it: prepare the alias now, without any
	// provider request, and let the certificate follow once the machine runs.
	var autoPrepare, repairs []provision
	if !e.caRepairDone {
		// Once per run: an alias whose gateway host trust is missing from
		// known_hosts (for example after an interrupted write) is rewritten.
		e.caRepairDone = true
		for _, m := range e.st.Machines {
			if m.Demo || m.SSHAlias == "" || m.SSHKnownHostsPath == "" || e.noAutoAlias {
				continue
			}
			if _, _, err := sshconfig.ReadHostCA(m.SSHKnownHostsPath, m.SSHAlias); err != nil {
				repairs = append(repairs, provision{m.ID, m.SSHAlias})
			}
		}
	}
	for _, m := range e.st.Machines {
		if m.Demo || m.SSHAlias != "" || m.SSHAutoOff || e.noAutoAlias || m.Uncertain || m.ProviderID == "" ||
			strings.EqualFold(m.State, "RUNNING") || e.sshRefreshBusy[m.ID] || e.sshRefreshRetryAt[m.ID].After(now) {
			continue
		}
		if ai := accountIndex(&e.st, m.Account); ai < 0 || !e.st.Accounts[ai].Enabled {
			continue
		}
		alias := sshconfig.SuggestAlias(m.Name)
		base := alias
		for n := 2; taken[strings.ToLower(alias)]; n++ {
			alias = fmt.Sprintf("%s-%d", strings.TrimRight(base[:min(len(base), 58)], "-._"), n)
		}
		taken[strings.ToLower(alias)] = true
		e.sshRefreshBusy[m.ID] = true
		e.wg.Add(1)
		autoPrepare = append(autoPrepare, provision{m.ID, alias})
	}
	for _, m := range e.st.Machines {
		needsAlias := !m.Demo && m.SSHAlias == "" && !m.SSHAutoOff && !e.noAutoAlias
		if m.Demo || (!needsAlias && (m.SSHAlias == "" || m.SSHPrivateKeyPath == "")) ||
			!strings.EqualFold(m.State, "RUNNING") || m.Uncertain || m.Seen.IsZero() || now.Sub(m.Seen) > 45*time.Second ||
			m.CooldownUntil.After(now) || e.sshRefreshBusy[m.ID] || e.sshRefreshRetryAt[m.ID].After(now) {
			continue
		}
		ai := accountIndex(&e.st, m.Account)
		if ai < 0 || !e.st.Accounts[ai].Enabled || e.st.Accounts[ai].RateLimitedUntil.After(now) || e.keys[m.Account] == "" {
			continue
		}
		if needsAlias {
			// Create the alias from the machine name, e.g. ssh my-machine.
			alias := sshconfig.SuggestAlias(m.Name)
			base := alias
			for n := 2; taken[strings.ToLower(alias)]; n++ {
				alias = fmt.Sprintf("%s-%d", strings.TrimRight(base[:min(len(base), 58)], "-._"), n)
			}
			taken[strings.ToLower(alias)] = true
			e.sshRefreshBusy[m.ID] = true
			e.wg.Add(1)
			autoProvision = append(autoProvision, provision{m.ID, alias})
			continue
		}
		if !m.SSHCertificateExpiresAt.IsZero() && m.SSHCertificateExpiresAt.After(now.Add(SSHCertificateAutoRenewWindow)) {
			continue
		}
		e.sshRefreshBusy[m.ID] = true
		e.wg.Add(1)
		autoSSHRefresh = append(autoSSHRefresh, m.ID)
	}
	// Look up where each running machine is, at most once a day, over its own
	// SSH alias. Paused machines are never contacted.
	var autoLocate []string
	for _, m := range e.st.Machines {
		if m.Demo || m.SSHAlias == "" || m.SSHPrivateKeyPath == "" || !strings.EqualFold(m.State, "RUNNING") ||
			m.Uncertain || m.Seen.IsZero() || now.Sub(m.Seen) > 45*time.Second ||
			m.SSHCertificateExpiresAt.IsZero() || !m.SSHCertificateExpiresAt.After(now.Add(5*time.Minute)) ||
			(!m.LocationAt.IsZero() && now.Sub(m.LocationAt) < locationRefresh) ||
			e.locBusy[m.ID] || e.locRetryAt[m.ID].After(now) || e.sshRefreshBusy[m.ID] || e.noAutoAlias {
			continue
		}
		e.locBusy[m.ID] = true
		e.wg.Add(1)
		autoLocate = append(autoLocate, m.ID)
	}
	e.mu.Unlock()
	for _, mid := range autoLocate {
		go e.refreshLocation(mid)
	}
	for _, pr := range autoProvision {
		go e.autoProvisionSSHAlias(pr.mid, pr.alias)
	}
	for _, pr := range autoPrepare {
		go e.autoPrepareSSHAlias(pr.mid, pr.alias)
	}
	if len(repairs) > 0 {
		e.wg.Add(1)
		go func() {
			defer e.wg.Done()
			for _, pr := range repairs {
				_ = e.PrepareSSHAliasOffline(pr.mid, pr.alias) // best effort, silent
			}
		}()
	}
	for _, mid := range autoSSHRefresh {
		go e.autoRefreshSSHCertificate(mid)
	}
	for _, mid := range alwaysOnDue {
		if err := e.queueAction(mid, "Resume", ""); err != nil {
			e.mu.Lock()
			_ = e.change(func(s *State) error {
				if i := machineIndex(s, mid); i >= 0 {
					addEvent(s, s.Machines[i].Name, "Always-on", "RESUME NOT SUBMITTED · "+err.Error(), time.Now().UTC())
				}
				return nil
			})
			e.mu.Unlock()
		}
	}
	for _, scheduled := range dueLive {
		if err := e.queueScheduledAction(scheduled.taskID, scheduled.machineID, scheduled.action); err != nil {
			e.mu.Lock()
			_ = e.change(func(s *State) error {
				for ti := range s.Tasks {
					task := &s.Tasks[ti]
					if task.ID != scheduled.taskID {
						continue
					}
					task.Dispatching = false
					if task.Recurrence == "" || strings.EqualFold(task.Recurrence, "ONCE") {
						task.Enabled = false
					}
					task.LastAttemptAt = time.Now().UTC()
					task.LastResult, task.LastError = "NOT SUBMITTED", err.Error()
					addTaskEvent(s, task.ID, scheduled.machineID, scheduled.action, "NOT SUBMITTED · "+err.Error(), task.LastAttemptAt)
					break
				}
				return nil
			})
			e.mu.Unlock()
		}
	}
}

func RuntimeSource(m Machine, from, to time.Time) string {
	seen := map[string]bool{}
	for _, session := range m.Sessions {
		if session.End.After(from) && session.Start.Before(to) {
			source := session.Source
			if source == "" {
				source = "poll observation"
			}
			seen[source] = true
		}
	}
	if len(seen) == 0 {
		if m.Demo {
			return "simulation"
		}
		return "unknown"
	}
	if len(seen) > 1 {
		return "mixed"
	}
	for source := range seen {
		return source
	}
	return "unknown"
}

func Export(w io.Writer, s State, from, to time.Time) error {
	c := csv.NewWriter(w)
	_ = c.Write([]string{"account_id", "account", "machine_id", "provider_machine_id", "machine", "demo", "period_start_utc", "period_end_utc", "observed_seconds", "confidence", "source"})
	for _, m := range s.Machines {
		confidence := Confidence(m)
		_ = c.Write([]string{m.Account, csvSafe(accountName(s, m.Account)), m.ID, m.ProviderID, csvSafe(m.Name), fmt.Sprint(m.Demo), from.UTC().Format(time.RFC3339), to.UTC().Format(time.RFC3339), fmt.Sprint(int64(TotalAt(m, from, to, true) / time.Second)), confidence})
	}
	c.Flush()
	return c.Error()
}
func csvSafe(s string) string {
	t := strings.TrimLeft(s, " \t\r\n")
	if len(t) > 0 && strings.ContainsRune("=+-@", rune(t[0])) || strings.HasPrefix(s, "\t") || strings.HasPrefix(s, "\r") {
		return "'" + s
	}
	return s
}
func Filter(s State, query, state string, live bool) []Machine {
	var out []Machine
	for _, m := range s.Machines {
		if m.Demo != !live {
			continue
		}
		if state != "ALL" && m.State != state {
			continue
		}
		if strings.Contains(strings.ToLower(m.Name+" "+accountName(s, m.Account)+" "+m.State+" "+m.Health+" "+m.ProviderID), strings.ToLower(query)) {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// ExportPortableSnapshot captures all durable VPS/account settings and the secrets
// required to reconnect after a Windows reinstall. It refuses partial exports when an
// account credential or an SSH key pair required by a saved alias is missing.
func (e *Engine) ExportPortableSnapshot() (PortableSnapshot, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out PortableSnapshot
	if e.closed {
		return out, fmt.Errorf("application is closing")
	}
	if len(e.busy) > 0 || len(e.machineBusy) > 0 {
		return out, fmt.Errorf("wait for account synchronization and VPS operations to finish before exporting")
	}
	for _, op := range e.st.Operations {
		if activeOperation(op.State) {
			return out, fmt.Errorf("reconcile pending VPS operations before creating a migration backup")
		}
	}
	s := clone(e.st)
	for i := range s.Machines {
		m := &s.Machines[i]
		if m.Demo {
			return out, fmt.Errorf("unexpected demo VPS record found; refresh inventory before exporting")
		}
		if m.State == "RUNNING" && !m.Uncertain && len(m.Sessions) > 0 {
			last := &m.Sessions[len(m.Sessions)-1]
			elapsed := e.runtimeBase[m.ID]
			if anchor, ok := e.runtimeAnchor[m.ID]; ok {
				elapsed += time.Since(anchor)
			}
			if elapsed >= 0 {
				last.End = last.Start.Add(elapsed)
			}
		}
	}
	credentials := make(map[string]string, len(s.Accounts))
	sshKeys := map[string]SSHKeyMaterial{}
	cs, hasCredentialStore := e.store.(CredentialStore)
	for _, account := range s.Accounts {
		if account.Demo {
			return out, fmt.Errorf("demo accounts cannot be included in a real VPS migration backup")
		}
		key := e.keys[account.ID]
		if key == "" && hasCredentialStore {
			var err error
			key, err = cs.LoadCredential(account.ID)
			if err != nil {
				return out, fmt.Errorf("could not read API credential for account %q: %w", account.Name, err)
			}
		}
		if key == "" || keyID(key) != account.ID {
			return out, fmt.Errorf("account %q is missing its saved API key; reconnect that account before exporting a complete backup", account.Name)
		}
		credentials[account.ID] = key
		privatePath, err := accountSSHKeyPath(account.ID)
		if err != nil {
			return out, err
		}
		private, privateErr := os.ReadFile(privatePath)
		public, publicErr := os.ReadFile(privatePath + ".pub")
		needsSSH := false
		for _, machine := range s.Machines {
			if machine.Account == account.ID && machine.SSHAlias != "" {
				needsSSH = true
				break
			}
		}
		if os.IsNotExist(privateErr) && os.IsNotExist(publicErr) && !needsSSH {
			continue
		}
		if privateErr != nil || publicErr != nil {
			return out, fmt.Errorf("account %q has an incomplete SSH key pair; repair or regenerate its SSH alias before exporting", account.Name)
		}
		if !strings.Contains(string(private), "BEGIN OPENSSH PRIVATE KEY") || !strings.HasPrefix(strings.TrimSpace(string(public)), "ssh-ed25519 ") {
			return out, fmt.Errorf("account %q has an invalid SSH key pair; regenerate its SSH alias before exporting", account.Name)
		}
		sshKeys[account.ID] = SSHKeyMaterial{Private: append([]byte(nil), private...), Public: append([]byte(nil), public...)}
	}
	out = PortableSnapshot{State: s, Credentials: credentials, SSHKeys: sshKeys}
	return out, nil
}

// ValidatePortableSnapshot performs side-effect-free validation for restore previews.
func ValidatePortableSnapshot(in PortableSnapshot) error {
	if err := ValidateProductState(in.State); err != nil {
		return fmt.Errorf("migration backup product settings are invalid: %w", err)
	}
	if in.State.Notifications.WarningMinutes < 0 || in.State.Notifications.WarningMinutes > 1440 {
		return fmt.Errorf("migration backup contains an invalid notification warning interval")
	}
	if in.State.Poll < 5 || in.State.Poll > 120 {
		return fmt.Errorf("migration backup has an invalid polling interval")
	}
	if len(in.State.Accounts) == 0 && len(in.State.Machines) > 0 {
		return fmt.Errorf("migration backup contains VPS records without accounts")
	}
	accountIDs := map[string]bool{}
	for _, account := range in.State.Accounts {
		if account.ID == "" || account.Demo || accountIDs[account.ID] {
			return fmt.Errorf("migration backup contains an invalid or duplicate account")
		}
		accountIDs[account.ID] = true
		key := in.Credentials[account.ID]
		if key == "" || keyID(key) != account.ID {
			return fmt.Errorf("migration backup is missing a valid API key for account %q", account.Name)
		}
	}
	machineIDs, aliases, aliasAccounts := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, machine := range in.State.Machines {
		if machine.ID == "" || machine.Demo || machineIDs[machine.ID] || !accountIDs[machine.Account] || machine.ProviderID == "" {
			return fmt.Errorf("migration backup contains an invalid VPS or account reference")
		}
		machineIDs[machine.ID] = true
		if machine.SSHAlias != "" {
			if err := sshconfig.ValidateAlias(machine.SSHAlias); err != nil {
				return fmt.Errorf("invalid SSH alias for %q: %w", machine.Name, err)
			}
			alias := strings.ToLower(machine.SSHAlias)
			if aliases[alias] {
				return fmt.Errorf("migration backup contains duplicate SSH alias %q", machine.SSHAlias)
			}
			aliases[alias] = true
			aliasAccounts[machine.Account] = true
		}
	}
	for accountID := range aliasAccounts {
		if _, ok := in.SSHKeys[accountID]; !ok {
			return fmt.Errorf("migration backup is missing the SSH private key for account %s", accountID)
		}
	}
	for accountID := range in.Credentials {
		if !accountIDs[accountID] {
			return fmt.Errorf("migration backup contains a credential for an unknown account")
		}
	}
	for accountID, pair := range in.SSHKeys {
		if !accountIDs[accountID] || len(pair.Private) == 0 || len(pair.Private) > 64<<10 || len(pair.Public) == 0 || len(pair.Public) > 16<<10 {
			return fmt.Errorf("migration backup contains an invalid SSH key pair")
		}
		if !strings.Contains(string(pair.Private), "BEGIN OPENSSH PRIVATE KEY") || !strings.HasPrefix(strings.TrimSpace(string(pair.Public)), "ssh-ed25519 ") {
			return fmt.Errorf("migration backup contains an unsupported SSH key format")
		}
	}
	taskIDs := map[string]bool{}
	for _, task := range in.State.Tasks {
		if task.ID == "" || taskIDs[task.ID] || task.Demo || !machineIDs[task.Machine] {
			return fmt.Errorf("migration backup contains an invalid schedule or a schedule referencing an unknown VPS")
		}
		taskIDs[task.ID] = true
		if task.Action != "Pause" && task.Action != "Resume" {
			return fmt.Errorf("migration backup contains an unsupported scheduled action")
		}
		recurrence := strings.ToUpper(task.Recurrence)
		if recurrence != "" && recurrence != "ONCE" && recurrence != "DAILY" && recurrence != "WEEKLY" {
			return fmt.Errorf("migration backup contains an unsupported schedule recurrence")
		}
		if recurrence == "DAILY" || recurrence == "WEEKLY" {
			if _, err := NextScheduledOccurrence(time.Now(), recurrence, task.TimeZone, task.LocalTime, task.Weekdays); err != nil {
				return fmt.Errorf("migration backup contains an invalid schedule: %w", err)
			}
		}
	}
	opIDs := map[string]bool{}
	for _, op := range in.State.Operations {
		if op.ID == "" || opIDs[op.ID] || op.MachineID == "" || !machineIDs[op.MachineID] {
			return fmt.Errorf("migration backup contains an invalid operation or an operation referencing an unknown VPS")
		}
		opIDs[op.ID] = true
		if op.Action != "Pause" && op.Action != "Resume" {
			return fmt.Errorf("migration backup contains an unsupported lifecycle action")
		}
		if mi := machineIndex(&in.State, op.MachineID); mi >= 0 {
			m := in.State.Machines[mi]
			if op.AccountID != "" && op.AccountID != m.Account || op.ProviderMachineID != "" && op.ProviderMachineID != m.ProviderID {
				return fmt.Errorf("migration backup contains a cross-workspace operation reference")
			}
		}
	}
	return nil
}

func withRollbackError(cause error, rollbackErrs ...error) error {
	joined := errors.Join(rollbackErrs...)
	if joined != nil {
		return fmt.Errorf("%w; rollback was incomplete: %v", cause, joined)
	}
	return cause
}

// RestorePortableSnapshot imports a decrypted, already-authenticated migration payload.
// It rebinds SSH paths to the current Windows user, restores API keys to Credential Manager,
// and marks provider state uncertain until a fresh account sync confirms reality.
func (e *Engine) RestorePortableSnapshot(in PortableSnapshot) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return fmt.Errorf("application is closing")
	}
	if len(e.busy) > 0 || len(e.machineBusy) > 0 {
		return fmt.Errorf("wait for account synchronization and VPS operations to finish before importing")
	}
	for _, op := range e.st.Operations {
		if activeOperation(op.State) {
			return fmt.Errorf("reconcile pending operations before importing a migration backup")
		}
	}
	if err := ValidatePortableSnapshot(in); err != nil {
		return err
	}
	cs, ok := e.store.(CredentialStore)
	if !ok {
		return fmt.Errorf("this installation cannot restore Windows Credential Manager credentials")
	}
	// Stage SSH files and remember prior bytes so an unsuccessful import can roll back.
	type priorFile struct {
		path    string
		data    []byte
		existed bool
	}
	var changedFiles []priorFile
	rollbackFiles := func() error {
		var rollbackErrs []error
		for i := len(changedFiles) - 1; i >= 0; i-- {
			f := changedFiles[i]
			var rollbackErr error
			if f.existed {
				rollbackErr = writeSSHMaterial(f.path, string(f.data))
			} else {
				rollbackErr = os.Remove(f.path)
				if os.IsNotExist(rollbackErr) {
					rollbackErr = nil
				}
			}
			if rollbackErr != nil {
				rollbackErrs = append(rollbackErrs, fmt.Errorf("restore SSH file %s: %w", f.path, rollbackErr))
			}
		}
		return errors.Join(rollbackErrs...)
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return fmt.Errorf("could not locate the current Windows user profile")
	}
	sshDir := filepath.Join(home, ".ssh")
	if err = os.MkdirAll(sshDir, 0700); err != nil {
		return err
	}
	newState := clone(in.State)
	if newState.Notifications == (NotificationRules{}) {
		newState.Notifications = DefaultNotificationRules()
	}
	now := time.Now().UTC()
	for i := range newState.Accounts {
		a := &newState.Accounts[i]
		if !a.Enabled {
			a.Health = "Disabled"
		} else {
			a.Health = "Reconnecting"
			a.Next = now
		}
	}
	for i := range newState.Machines {
		m := &newState.Machines[i]
		m.Uncertain = true
		m.CooldownNotificationPending = false
		m.CooldownWarningPending = false
		m.SSHReconnectReady = false
		// A previous one-shot auto-connect arm is session intent, not a durable
		// migration setting. Require the user to arm it again after restore.
		m.AutoReconnectSSH = false
		m.AlwaysOn, m.AlwaysOnDryRun, m.AlwaysOnAttempts, m.AlwaysOnLastAttempt = false, false, 0, time.Time{}
		m.SSHCertificateExpiresAt = time.Time{} // certificates are short-lived and never migrated
		m.SSHCertificateExpiryNotifiedAt = time.Time{}
		m.SSHKnownHostsPath = filepath.Join(sshDir, "known_hosts")
		if ai := accountIndex(&newState, m.Account); ai >= 0 && !newState.Accounts[ai].Enabled {
			m.Health = "Account disabled"
		} else {
			m.Health = "Reconnect required"
		}
		if _, hasKey := in.SSHKeys[m.Account]; hasKey {
			privatePath, pathErr := accountSSHKeyPath(m.Account)
			if pathErr != nil {
				return withRollbackError(pathErr, rollbackFiles())
			}
			for _, path := range []string{privatePath, privatePath + ".pub"} {
				old, readErr := os.ReadFile(path)
				if readErr != nil && !os.IsNotExist(readErr) {
					return withRollbackError(readErr, rollbackFiles())
				}
				changedFiles = append(changedFiles, priorFile{path: path, data: old, existed: readErr == nil})
			}
			if err = writeSSHMaterial(privatePath, string(in.SSHKeys[m.Account].Private)); err != nil {
				return withRollbackError(err, rollbackFiles())
			}
			if err = writeSSHMaterial(privatePath+".pub", string(in.SSHKeys[m.Account].Public)); err != nil {
				return withRollbackError(err, rollbackFiles())
			}
			m.SSHPrivateKeyPath = privatePath
			m.SSHCertificatePath = privatePath + "-cert.pub"
		} else {
			m.SSHPrivateKeyPath = ""
			m.SSHCertificatePath = ""
		}
	}
	// Capture every affected credential before changing Credential Manager. A read error
	// aborts the import because rollback could not otherwise be guaranteed.
	oldCredentials := map[string]string{}
	credentialExisted := map[string]bool{}
	affected := map[string]bool{}
	for _, account := range e.st.Accounts {
		affected[account.ID] = true
	}
	for aid := range in.Credentials {
		affected[aid] = true
	}
	for aid := range affected {
		old, loadErr := cs.LoadCredential(aid)
		if loadErr != nil {
			return withRollbackError(fmt.Errorf("could not snapshot existing credential for account %s: %w", aid, loadErr), rollbackFiles())
		}
		if old == "" {
			old = e.keys[aid]
		}
		oldCredentials[aid] = old
		credentialExisted[aid] = old != ""
	}
	rollbackCredentials := func() error {
		var rollbackErrs []error
		for aid := range affected {
			var rollbackErr error
			if credentialExisted[aid] {
				rollbackErr = cs.SaveCredential(aid, oldCredentials[aid])
			} else {
				rollbackErr = cs.DeleteCredential(aid)
			}
			if rollbackErr != nil {
				rollbackErrs = append(rollbackErrs, fmt.Errorf("restore credential for %s: %w", aid, rollbackErr))
			}
		}
		return errors.Join(rollbackErrs...)
	}
	newKeys := make(map[string]string, len(in.Credentials))
	for aid, secret := range in.Credentials {
		if err = cs.SaveCredential(aid, secret); err != nil {
			cause := fmt.Errorf("could not restore API credential for account %s: %w", aid, err)
			return withRollbackError(cause, rollbackCredentials(), rollbackFiles())
		}
		newKeys[aid] = secret
	}
	// Remove credentials for workspaces that the imported snapshot replaces.
	for _, account := range e.st.Accounts {
		if _, keep := newKeys[account.ID]; !keep {
			if err = cs.DeleteCredential(account.ID); err != nil {
				cause := fmt.Errorf("could not remove replaced workspace credential %s: %w", account.ID, err)
				return withRollbackError(cause, rollbackCredentials(), rollbackFiles())
			}
		}
	}
	for i := range newState.Operations {
		if activeOperation(newState.Operations[i].State) {
			newState.Operations[i].PreviousState = newState.Operations[i].State
			newState.Operations[i].State = "INTERRUPTED"
			newState.Operations[i].Error = "Imported from a migration backup; provider state must be reconciled before another lifecycle action."
			newState.Operations[i].UpdatedAt = now
		}
	}
	newState.Events = append([]Event{{At: now, Machine: "Application", Action: "Import migration backup", Result: "RESTORED · API credentials imported · provider states marked uncertain"}}, newState.Events...)
	if err = e.change(func(s *State) error { *s = newState; return nil }); err != nil {
		return withRollbackError(err, rollbackCredentials(), rollbackFiles())
	}

	e.keys = newKeys
	e.liveWritesEnabled = false // restoring credentials/data always returns the session to read-only mode
	e.runtimeBase = map[string]time.Duration{}
	e.runtimeAnchor = map[string]time.Time{}
	for _, m := range e.st.Machines {
		e.resetRuntimeAnchorLocked(m.ID, now)
	}
	return nil
}

// Backup delegates to the platform SQLite online-backup implementation.
func (e *Engine) Backup(path string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	bs, ok := e.store.(interface{ Backup(string) error })
	if !ok {
		return fmt.Errorf("database backup is not supported by this store")
	}
	return bs.Backup(path)
}

// VerifyBackup performs a read-only integrity and application-payload check on a
// database snapshot. It never restores or mutates the active application state.
func (e *Engine) VerifyBackup(path string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return fmt.Errorf("application is closing")
	}
	verifier, ok := e.store.(interface{ VerifyBackup(string) error })
	if !ok {
		return fmt.Errorf("database backup verification is not supported by this store")
	}
	return verifier.VerifyBackup(path)
}

// Export writes a consistent snapshot, extending open running intervals with the in-process monotonic clock.
func (e *Engine) Export(w io.Writer, from, to time.Time) error {
	e.mu.Lock()
	s := clone(e.st)
	for i := range s.Machines {
		m := &s.Machines[i]
		if m.State == "RUNNING" && !m.Uncertain && len(m.Sessions) > 0 {
			last := &m.Sessions[len(m.Sessions)-1]
			elapsed := e.runtimeBase[m.ID]
			if anchor, ok := e.runtimeAnchor[m.ID]; ok {
				elapsed += time.Since(anchor)
			}
			if elapsed >= 0 {
				last.End = last.Start.Add(elapsed)
			}
		}
	}
	e.mu.Unlock()
	return Export(w, s, from, to)
}

// Restore applies a validated SQLite backup. The engine must be idle so no in-flight
// poll or provider operation can write into the restored database concurrently.
func (e *Engine) Restore(path string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return fmt.Errorf("application is closing")
	}
	if len(e.busy) > 0 || len(e.machineBusy) > 0 {
		return fmt.Errorf("wait for account synchronization and lifecycle operations to finish before restoring")
	}
	for _, op := range e.st.Operations {
		if activeOperation(op.State) {
			return fmt.Errorf("reconcile or finish pending operations before restoring")
		}
	}
	rs, ok := e.store.(interface{ Restore(string) (State, error) })
	if !ok {
		return fmt.Errorf("database restore is not supported by this store")
	}
	next, err := rs.Restore(path)
	if err != nil {
		return err
	}
	if next.Poll < 5 || next.Poll > 120 {
		return fmt.Errorf("restored database has an invalid polling interval")
	}
	purgeDemoState(&next)
	if err := ValidateProductState(next); err != nil {
		return fmt.Errorf("restored database product settings are invalid: %w", err)
	}
	if next.Notifications == (NotificationRules{}) {
		next.Notifications = DefaultNotificationRules()
	}
	now := time.Now().UTC()
	e.keys = map[string]string{}
	e.busy = map[string]bool{}
	e.machineBusy = map[string]bool{}
	e.runtimeBase = map[string]time.Duration{}
	e.runtimeAnchor = map[string]time.Time{}
	for i := range next.Accounts {
		a := &next.Accounts[i]
		if cs, ok := e.store.(CredentialStore); ok {
			key, loadErr := cs.LoadCredential(a.ID)
			if loadErr == nil && key != "" {
				e.keys[a.ID] = key
			}
		}
		if !a.Enabled {
			a.Health = "Disabled"
		} else if e.keys[a.ID] != "" {
			a.Health = "Reconnecting"
			a.Next = now
		} else {
			a.Health = "Reconnect required"
		}
	}
	for i := range next.Machines {
		m := &next.Machines[i]
		m.Uncertain = true
		if ai := accountIndex(&next, m.Account); ai >= 0 && !next.Accounts[ai].Enabled {
			m.Health = "Account disabled"
		} else if e.keys[m.Account] != "" {
			m.Health = "Reconnecting"
		} else {
			m.Health = "Reconnect required"
		}
	}
	for i := range next.Operations {
		if activeOperation(next.Operations[i].State) {
			next.Operations[i].State = "INTERRUPTED"
			next.Operations[i].Error = "Restored from backup; reconcile provider state before retrying."
			next.Operations[i].UpdatedAt = now
		}
	}
	next.Events = append([]Event{{At: now, Machine: "Application", Action: "Restore database", Result: "RESTORED FROM BACKUP · PROVIDER STATES MARKED UNCERTAIN"}}, next.Events...)
	e.st = next
	e.liveWritesEnabled = false
	for i := range e.st.Machines {
		e.resetRuntimeAnchorLocked(e.st.Machines[i].ID, now)
	}
	if err := e.store.Save(e.st); err != nil {
		e.err = "Restored database but could not persist reconciliation markers: " + err.Error()
		return err
	}
	e.err = ""
	return nil
}
