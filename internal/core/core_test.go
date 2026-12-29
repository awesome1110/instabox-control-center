package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"instabox.local/controlcenter/internal/sshconfig"
)

func TestRuntimeGap(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	m := Machine{}
	Observe(&m, "RUNNING", now)
	Observe(&m, "RUNNING", now.Add(15*time.Second))
	Observe(&m, "RUNNING", now.Add(15*time.Second))
	Observe(&m, "PAUSED", now.Add(30*time.Second))
	Observe(&m, "RUNNING", now.Add(time.Minute))
	Observe(&m, "RUNNING", now.Add(75*time.Second))
	m.Uncertain = true
	Observe(&m, "RUNNING", now.Add(time.Hour))
	Observe(&m, "RUNNING", now.Add(time.Hour+15*time.Second))
	if len(m.Sessions) != 3 || Total(m, now, now.Add(2*time.Hour)) != 45*time.Second {
		t.Fatalf("bad sessions: %+v", m.Sessions)
	}
	if CurrentAt(m, now.Add(time.Hour+30*time.Second)) != 30*time.Second {
		t.Fatal("current duration must advance without waiting for another poll")
	}
}
func TestSeparateAccountsAndDemoActions(t *testing.T) {
	s := Seed(time.Now())
	m := s.Machines[0]
	s.Machines = append(s.Machines, Machine{ID: "live/a", Account: "live", Name: m.Name, State: "RUNNING"})
	if err := act(&s, "live/a", "Pause", time.Now()); err == nil {
		t.Fatal("demo helper must not allow live writes")
	}
	if err := act(&s, m.ID, "Pause", time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if s.Machines[0].State != "PAUSED" || s.Machines[len(s.Machines)-1].State != "RUNNING" {
		t.Fatal("state isolation")
	}
	if err := act(&s, m.ID, "Pause", time.Now().Add(time.Second)); err == nil {
		t.Fatal("duplicate accepted")
	}
}
func TestWindowAndCSV(t *testing.T) {
	n := time.Now().UTC()
	m := Machine{Name: "=formula", State: "RUNNING", Sessions: []Session{{Start: n.Add(-2 * time.Hour), End: n}}}
	if Total(m, n.Add(-time.Hour), n) != time.Hour {
		t.Fatal("overlap")
	}
	if TotalAt(m, n.Add(-time.Hour), n, true) != time.Hour {
		t.Fatal("open interval accounting")
	}
	var b bytes.Buffer
	if Export(&b, State{Machines: []Machine{m}}, n.Add(-time.Hour), n) != nil || !strings.Contains(b.String(), "'=formula") {
		t.Fatal(b.String())
	}
}
func TestNewInstallStartsWithNoHypotheticalVPS(t *testing.T) {
	store := &memStore{}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	s, _ := e.Snapshot()
	if len(s.Accounts) != 0 || len(s.Machines) != 0 {
		t.Fatalf("fresh install must not invent workspaces or VPSs: accounts=%d machines=%d", len(s.Accounts), len(s.Machines))
	}
	if s.Poll != 15 {
		t.Fatalf("default poll interval = %d, want 15", s.Poll)
	}
}

func TestUpgradePurgesOnlyLegacyDemoRecords(t *testing.T) {
	legacy := Seed(time.Now().UTC())
	legacy.Accounts = append(legacy.Accounts, Account{ID: "real-account", Name: "Production", Enabled: true, Health: "Connected"})
	legacy.Machines = append(legacy.Machines, Machine{ID: "real-account/real-vps", ProviderID: "real-vps", Account: "real-account", Name: "actual-provider-machine", State: "RUNNING"})
	legacy.Operations = append(legacy.Operations,
		Operation{ID: "demo-op", AccountID: legacy.Accounts[0].ID, MachineID: legacy.Machines[0].ID, State: "SUCCEEDED"},
		Operation{ID: "real-op", AccountID: "real-account", MachineID: "real-account/real-vps", State: "SUCCEEDED"},
	)
	legacy.Tasks = append(legacy.Tasks,
		Task{ID: "demo-task", Machine: legacy.Machines[0].ID, Demo: true},
		Task{ID: "real-task", Machine: "real-account/real-vps"},
	)
	store := &memStore{s: legacy}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	s, _ := e.Snapshot()
	if len(s.Accounts) != 1 || s.Accounts[0].ID != "real-account" {
		t.Fatalf("real account not preserved or demo account remains: %+v", s.Accounts)
	}
	if len(s.Machines) != 1 || s.Machines[0].ID != "real-account/real-vps" {
		t.Fatalf("real provider VPS not preserved or demo VPS remains: %+v", s.Machines)
	}
	if len(s.Operations) != 1 || s.Operations[0].ID != "real-op" {
		t.Fatalf("operation cleanup/preservation incorrect: %+v", s.Operations)
	}
	if len(s.Tasks) != 1 || s.Tasks[0].ID != "real-task" {
		t.Fatalf("task cleanup/preservation incorrect: %+v", s.Tasks)
	}
}

func TestSSHAliasPersistsOnlyForRealMachines(t *testing.T) {
	store := &memStore{s: State{
		Poll:     15,
		Accounts: []Account{{ID: "account-1", Name: "Production", Enabled: true}},
		Machines: []Machine{{ID: "account-1/machine-1", ProviderID: "m_1", Account: "account-1", Name: "production-box", State: "RUNNING"}},
	}}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if err := e.SetSSHAlias("account-1/machine-1", "myvps1"); err != nil {
		t.Fatal(err)
	}
	s, _ := e.Snapshot()
	if s.Machines[0].SSHAlias != "myvps1" {
		t.Fatalf("SSH alias was not persisted: %+v", s.Machines[0])
	}
	if err := e.SetSSHAlias("account-1/machine-1", "bad alias"); err == nil {
		t.Fatal("invalid SSH alias was accepted")
	}
}

func TestSSHAliasCannotBeSetOnDemoMachine(t *testing.T) {
	store := &memStore{}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	e.mu.Lock()
	e.st = Seed(time.Now().UTC())
	demoID := e.st.Machines[0].ID
	e.mu.Unlock()
	if err := e.SetSSHAlias(demoID, "myvps1"); err == nil {
		t.Fatal("demo machine must not receive an SSH alias")
	}
}

func TestAPIContract(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != "fake" {
			t.Error("missing documented X-API-Key header")
		}
		switch {
		case r.Method == "GET" && r.URL.Path == "/v1/me":
			w.Write([]byte(`{"userId":42,"login":"octocat"}`))
		case r.Method == "GET" && r.URL.Path == "/v1/machines":
			if r.URL.Query().Get("cursor") == "p2" {
				w.Write([]byte(`{"machines":[{"id":"m_2","name":"same","state":"suspended"}]}`))
			} else {
				w.Write([]byte(`{"machines":[{"id":"m_1","name":"same","state":"running"}],"nextCursor":"p2"}`))
			}
		case r.Method == "POST" && r.URL.Path == "/v1/machines/m_1/suspend":
			if r.Header.Get("Idempotency-Key") == "" {
				t.Error("missing idempotency key")
			}
			w.WriteHeader(http.StatusAccepted)
			w.Write([]byte(`{"id":"op_1","machineId":"m_1","type":"suspend","state":"queued"}`))
		case r.Method == "GET" && r.URL.Path == "/v1/operations/op_1":
			if r.URL.Query().Get("wait") != "25s" {
				t.Error("missing documented long poll")
			}
			w.Write([]byte(`{"id":"op_1","machineId":"m_1","type":"suspend","state":"succeeded"}`))
		case r.Method == "GET" && r.URL.Path == "/v1/machines/m_1":
			w.Write([]byte(`{"id":"m_1","name":"same","state":"suspended"}`))
		default:
			w.Header().Set("Retry-After", "180")
			w.WriteHeader(429)
			w.Write([]byte(`{"error":{"code":"rate_limited","message":"wait","retryAfterSeconds":180}}`))
		}
	}))
	defer srv.Close()
	a := NewAPI()
	a.base = srv.URL + "/v1"
	if v, e := a.Identity("fake"); e != nil || v != "42" {
		t.Fatal(v, e)
	}
	ms, e := a.Inventory("fake")
	if e != nil || len(ms) != 2 || Normalize(ms[1].State) != "PAUSED" {
		t.Fatal(ms, e)
	}
	op, e := a.SubmitLifecycle("fake", "m_1", "Pause", "idem-1")
	if e != nil || op.ID != "op_1" {
		t.Fatal(op, e)
	}
	po, e := a.Operation("fake", "op_1")
	if e != nil || po.State != "succeeded" {
		t.Fatal(po, e)
	}
	var v any
	e = a.request("fake", http.MethodGet, "/limit", nil, "", &v)
	var ae *APIError
	if !errors.As(e, &ae) || Backoff(e) < 179*time.Second || Backoff(e) > 180*time.Second {
		t.Fatalf("Retry-After was not preserved within the expected one-second precision window: %v", e)
	}
}
func TestPaginationFailClosed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"machines":[],"hasMore":true}`)) }))
	defer srv.Close()
	a := NewAPI()
	a.base = srv.URL
	if _, err := a.Inventory("fake"); err == nil {
		t.Fatal("missing cursor accepted")
	}
}

type memStore struct{ s State }

func (m *memStore) Load() (State, error) { return m.s, nil }
func (m *memStore) Save(s State) error   { m.s = clone(s); return nil }
func (m *memStore) Close() error         { return nil }

// addDemoFixture is used only by tests for legacy demo-only helper behavior.
// Production startup no longer seeds or retains synthetic VPS records.
func addDemoFixture(t *testing.T, e *Engine) string {
	t.Helper()
	fixture := Seed(time.Now().UTC())
	e.mu.Lock()
	defer e.mu.Unlock()
	e.st.Accounts = append(e.st.Accounts, fixture.Accounts...)
	e.st.Machines = append(e.st.Machines, fixture.Machines...)
	for _, m := range fixture.Machines {
		e.resetRuntimeAnchorLocked(m.ID, time.Now().UTC())
	}
	if err := e.store.Save(e.st); err != nil {
		t.Fatal(err)
	}
	return fixture.Machines[0].ID
}
func TestScheduleAndRestartPurgesLegacyDemoInventory(t *testing.T) {
	m := &memStore{}
	e, err := New(m)
	if err != nil {
		t.Fatal(err)
	}
	mid := addDemoFixture(t, e)
	at := time.Now().Add(10 * time.Second)
	if err = e.Schedule(mid, "Pause", at); err != nil {
		t.Fatal(err)
	}
	e.Tick(at.Add(time.Second))
	s, _ := e.Snapshot()
	v, ok := Find(s, mid)
	if !ok || v.State != "PAUSED" || s.Tasks[0].Enabled {
		t.Fatal("legacy demo fixture schedule not applied")
	}
	e.Close()
	e, err = New(m)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	s, _ = e.Snapshot()
	if len(s.Machines) != 0 || len(s.Accounts) != 0 || len(s.Tasks) != 0 {
		t.Fatalf("legacy synthetic inventory was not purged on upgrade: accounts=%d machines=%d tasks=%d", len(s.Accounts), len(s.Machines), len(s.Tasks))
	}
}

func TestLiveLifecycleOperationVerified(t *testing.T) {
	var machineReads atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != "fake" {
			t.Error("missing API key header")
		}
		switch {
		case r.Method == "GET" && r.URL.Path == "/v1/me":
			w.Write([]byte(`{"userId":123,"login":"test-user"}`))
		case r.Method == "GET" && r.URL.Path == "/v1/machines":
			w.Write([]byte(`{"machines":[{"id":"m_1","name":"live-box","state":"running"}]}`))
		case r.Method == "GET" && r.URL.Path == "/v1/machines/m_1":
			if machineReads.Add(1) == 1 {
				w.Write([]byte(`{"id":"m_1","name":"live-box","state":"running"}`))
			} else {
				w.Write([]byte(`{"id":"m_1","name":"live-box","state":"suspended"}`))
			}
		case r.Method == "POST" && r.URL.Path == "/v1/machines/m_1/suspend":
			if r.Header.Get("Idempotency-Key") == "" {
				t.Error("idempotency key missing")
			}
			w.WriteHeader(202)
			w.Write([]byte(`{"id":"op_1","machineId":"m_1","type":"suspend","state":"queued"}`))
		case r.Method == "GET" && r.URL.Path == "/v1/operations/op_1":
			w.Write([]byte(`{"id":"op_1","machineId":"m_1","type":"suspend","state":"succeeded"}`))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.String())
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	store := &memStore{}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	e.SetLiveWritesEnabled(true)
	e.api.base = srv.URL + "/v1"
	if err = e.Connect("Test account", "fake"); err != nil {
		t.Fatal(err)
	}
	s, _ := e.Snapshot()
	var liveMachine Machine
	for _, machine := range s.Machines {
		if !machine.Demo {
			liveMachine = machine
			break
		}
	}
	if liveMachine.ID == "" {
		t.Fatalf("live inventory missing: %+v", s.Machines)
	}
	mid := liveMachine.ID
	if err = e.Action(mid, "Pause"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		s, _ = e.Snapshot()
		if len(s.Operations) > 0 && s.Operations[0].State == "SUCCEEDED" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	s, _ = e.Snapshot()
	if len(s.Operations) != 1 || s.Operations[0].State != "SUCCEEDED" {
		b, _ := json.Marshal(s.Operations)
		t.Fatalf("operation did not succeed: %s", b)
	}
	m, _ := Find(s, mid)
	if m.State != "PAUSED" {
		t.Fatalf("final provider state not applied: %s", m.State)
	}
}

func TestAccountManagementPreservesMachineHistory(t *testing.T) {
	seed := Seed(time.Now().UTC())
	seed.Accounts = append(seed.Accounts, Account{ID: "acct-test", Name: "Production", Enabled: true, Health: "Connected"})
	seed.Machines = append(seed.Machines, Machine{ID: "acct-test/m_live", ProviderID: "m_live", Account: "acct-test", Name: "prod-01", State: "RUNNING"})
	store := &memStore{s: seed}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if err := e.RenameAccount("acct-test", "Primary production"); err != nil {
		t.Fatal(err)
	}
	if err := e.Toggle("acct-test"); err != nil {
		t.Fatal(err)
	}
	if err := e.RemoveAccount("acct-test"); err != nil {
		t.Fatal(err)
	}
	s, _ := e.Snapshot()
	if accountIndex(&s, "acct-test") >= 0 {
		t.Fatal("account should be removed")
	}
	if _, ok := Find(s, "acct-test/m_live"); !ok {
		t.Fatal("machine history must remain after account removal")
	}
}

func TestBulkActionReportsPartialFailure(t *testing.T) {
	store := &memStore{}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	addDemoFixture(t, e)
	s, _ := e.Snapshot()
	running := s.Machines[0].ID
	paused := s.Machines[2].ID
	errs := e.ActionBulk([]string{running, paused}, "Pause")
	if len(errs) != 1 {
		t.Fatalf("expected one ineligible-machine error, got %d", len(errs))
	}
	s, _ = e.Snapshot()
	m, _ := Find(s, running)
	if m.State != "PAUSED" {
		t.Fatalf("eligible machine was not paused: %s", m.State)
	}
}

func TestRemoteRuntimeUsesObservationBoundsWithoutUndocumentedStartField(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	m := Machine{}
	r := RemoteMachine{ID: "m_1", Name: "box", State: "running"}
	ObserveRemote(&m, r, now)
	if len(m.Sessions) != 1 || m.Sessions[0].Confidence != "OBSERVATION_BOUNDED" {
		t.Fatalf("runtime must be observation-bounded when no documented provider start time is present: %+v", m.Sessions)
	}
	if !m.LastStartedAt.Equal(now) {
		t.Fatalf("last started should be the best-known observation time: %v", m.LastStartedAt)
	}
}

func TestEngineCurrentRuntimeUsesMonotonicAnchor(t *testing.T) {
	store := &memStore{}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	addDemoFixture(t, e)
	s, _ := e.Snapshot()
	var running Machine
	for _, m := range s.Machines {
		if m.Demo && m.State == "RUNNING" {
			running = m
			break
		}
	}
	if running.ID == "" {
		t.Fatal("seeded running VPS not found")
	}
	before := e.CurrentDuration(running.ID)
	time.Sleep(30 * time.Millisecond)
	after := e.CurrentDuration(running.ID)
	if after <= before {
		t.Fatalf("monotonic current runtime did not advance: before=%v after=%v", before, after)
	}
	if e.RuntimeTotal(running.ID, time.Time{}, time.Now().UTC()) < before {
		t.Fatal("lifetime total should include current open session")
	}
}

func TestScheduledLivePauseUsesVerifiedOperationQueue(t *testing.T) {
	var detailReads atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != "fake" {
			t.Error("missing API key")
		}
		switch {
		case r.Method == "GET" && r.URL.Path == "/v1/me":
			w.Write([]byte(`{"userId":44,"orgId":"org-44"}`))
		case r.Method == "GET" && r.URL.Path == "/v1/machines":
			w.Write([]byte(`{"machines":[{"id":"m_sched","name":"scheduled-box","state":"running"}]}`))
		case r.Method == "GET" && r.URL.Path == "/v1/machines/m_sched":
			if detailReads.Add(1) == 1 {
				w.Write([]byte(`{"id":"m_sched","name":"scheduled-box","state":"running"}`))
			} else {
				w.Write([]byte(`{"id":"m_sched","name":"scheduled-box","state":"suspended"}`))
			}
		case r.Method == "POST" && r.URL.Path == "/v1/machines/m_sched/suspend":
			if r.Header.Get("Idempotency-Key") == "" {
				t.Error("scheduled operation missing idempotency key")
			}
			w.WriteHeader(202)
			w.Write([]byte(`{"id":"op_sched","machineId":"m_sched","type":"suspend","state":"queued"}`))
		case r.Method == "GET" && r.URL.Path == "/v1/operations/op_sched":
			w.Write([]byte(`{"id":"op_sched","machineId":"m_sched","type":"suspend","state":"succeeded"}`))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.String())
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	store := &memStore{}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	e.noAutoAlias = true
	e.SetLiveWritesEnabled(true)
	e.api.base = srv.URL + "/v1"
	if err = e.Connect("Schedule test", "fake"); err != nil {
		t.Fatal(err)
	}
	s, _ := e.Snapshot()
	var live Machine
	for _, m := range s.Machines {
		if !m.Demo {
			live = m
			break
		}
	}
	if live.ID == "" {
		t.Fatal("live machine not found")
	}
	e.mu.Lock()
	if i := accountIndex(&e.st, live.Account); i >= 0 {
		e.st.Accounts[i].Next = time.Now().Add(time.Hour)
		_ = e.store.Save(e.st)
	}
	e.mu.Unlock()
	at := time.Now().Add(time.Second)
	if err = e.ScheduleNamed(live.ID, "Pause", at, "Regression test pause"); err != nil {
		t.Fatal(err)
	}
	e.Tick(at.Add(2 * time.Second))
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		s, _ = e.Snapshot()
		if len(s.Operations) > 0 && s.Operations[0].State == "SUCCEEDED" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	s, _ = e.Snapshot()
	if len(s.Operations) != 1 || s.Operations[0].State != "SUCCEEDED" {
		t.Fatalf("scheduled action did not complete: %+v", s.Operations)
	}
	m, _ := Find(s, live.ID)
	if m.State != "PAUSED" {
		t.Fatalf("scheduled pause not verified: %s", m.State)
	}
	if s.Operations[0].TaskID == "" || len(s.Tasks) != 1 || s.Tasks[0].LastResult != "SUCCEEDED" || s.Tasks[0].Runs != 1 {
		t.Fatalf("scheduled operation outcome was not correlated to its task: operation=%+v task=%+v", s.Operations[0], s.Tasks)
	}
	correlated := false
	for _, event := range s.Events {
		if event.TaskID == s.Tasks[0].ID && strings.Contains(event.Result, "SUCCEEDED") {
			correlated = true
			break
		}
	}
	if !correlated {
		t.Fatal("automation history is missing the correlated successful operation event")
	}
}

func TestStaleMachineBecomesUncertainWithoutChangingLastProviderState(t *testing.T) {
	seed := Seed(time.Now().UTC())
	seed.Accounts = append(seed.Accounts, Account{ID: "acct-stale", Name: "Stale", Enabled: true})
	seed.Machines = append(seed.Machines, Machine{ID: "acct-stale/m1", ProviderID: "m1", Account: "acct-stale", Name: "stale-box", State: "RUNNING", Seen: time.Now().Add(-time.Minute), Health: "Connected", Sessions: []Session{{Start: time.Now().Add(-time.Hour), End: time.Now().Add(-time.Minute), Confidence: "OBSERVATION_BOUNDED"}}})
	store := &memStore{s: seed}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	e.mu.Lock()
	i := machineIndex(&e.st, "acct-stale/m1")
	e.st.Machines[i].Uncertain = false
	_ = e.store.Save(e.st)
	e.mu.Unlock()
	e.Tick(time.Now().UTC())
	s, _ := e.Snapshot()
	m, _ := Find(s, "acct-stale/m1")
	if !m.Uncertain || m.State != "RUNNING" || !strings.Contains(m.Health, "STALE") {
		t.Fatalf("stale state was not represented safely: %+v", m)
	}
	if e.CurrentDuration(m.ID) != 0 {
		t.Fatal("uncertain current runtime must not be counted")
	}
}

func TestUnknownProviderStateIsPreserved(t *testing.T) {
	now := time.Now().UTC()
	m := Machine{}
	r := RemoteMachine{ID: "m1", Name: "future", State: "new_provider_state"}
	ObserveRemote(&m, r, now)
	if m.State != "UNKNOWN" || m.ProviderState != "new_provider_state" {
		t.Fatalf("unknown state was not preserved: %+v", m)
	}
}

func TestOperationConflictReturnsExistingProviderOperationID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		w.Write([]byte(`{"error":{"code":"operation_conflict","message":"another operation is running","operationId":"op_existing"}}`))
	}))
	defer srv.Close()
	a := NewAPI()
	a.base = srv.URL
	_, err := a.SubmitLifecycle("fake", "m1", "Pause", "idem")
	var ae *APIError
	if !errors.As(err, &ae) || ae.Code != "operation_conflict" || ae.OperationID != "op_existing" {
		t.Fatalf("existing operation ID not captured: %#v %v", ae, err)
	}
}

type memCredentialStore struct {
	*memStore
	creds map[string]string
}

func (m *memCredentialStore) SaveCredential(id, key string) error      { m.creds[id] = key; return nil }
func (m *memCredentialStore) LoadCredential(id string) (string, error) { return m.creds[id], nil }
func (m *memCredentialStore) DeleteCredential(id string) error         { delete(m.creds, id); return nil }

func TestReplaceAccountKeyKeepsWorkspaceIdentity(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-API-Key")
		switch r.URL.Path {
		case "/v1/me":
			if key == "wrong-workspace-key" {
				w.Write([]byte(`{"userId":6,"orgId":"org-other"}`))
				return
			}
			if key != "old-key" && key != "new-key" {
				t.Errorf("unexpected key %q", key)
			}
			w.Write([]byte(`{"userId":5,"orgId":"org-stable"}`))
		case "/v1/machines":
			w.Write([]byte(`{"machines":[{"id":"m1","name":"production","state":"running"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	store := &memCredentialStore{memStore: &memStore{}, creds: map[string]string{}}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	e.api.base = srv.URL + "/v1"
	if err = e.Connect("Production", "old-key"); err != nil {
		t.Fatal(err)
	}
	s, _ := e.Snapshot()
	var aid string
	for _, a := range s.Accounts {
		if !a.Demo {
			aid = a.ID
			break
		}
	}
	if aid == "" {
		t.Fatal("connected account missing")
	}
	if err = e.ReplaceAccountKey(aid, "new-key"); err != nil {
		t.Fatal(err)
	}
	if e.keys[aid] != "new-key" || store.creds[aid] != "new-key" {
		t.Fatal("replacement key was not updated in memory and secure-store abstraction")
	}
	if err = e.ReplaceAccountKey(aid, "wrong-workspace-key"); err == nil {
		t.Fatal("cross-workspace key replacement must be rejected")
	}
}

type memRestoreStore struct {
	*memStore
	backup State
}

func (m *memRestoreStore) Restore(string) (State, error) { return clone(m.backup), nil }

func TestRestoreMarksProviderStateUncertain(t *testing.T) {
	backup := Seed(time.Now().UTC())
	backup.Poll = 30
	backup.Machines = append(backup.Machines, Machine{ID: "live-restore/m1", ProviderID: "m1", Account: "live-restore", Name: "restored-live", State: "RUNNING", Seen: time.Now().Add(-time.Minute), Sessions: []Session{{Start: time.Now().Add(-time.Hour), End: time.Now().Add(-time.Minute), Confidence: "OBSERVATION_BOUNDED"}}})
	backup.Accounts = append(backup.Accounts, Account{ID: "live-restore", Name: "Restored account", Enabled: true})
	store := &memRestoreStore{memStore: &memStore{}, backup: backup}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if err = e.Restore("backup.sqlite3"); err != nil {
		t.Fatal(err)
	}
	s, _ := e.Snapshot()
	m, ok := Find(s, "live-restore/m1")
	if !ok || !m.Uncertain || m.State != "RUNNING" {
		t.Fatalf("restored machine must retain last state but be uncertain: %+v", m)
	}
	if len(s.Events) == 0 || s.Events[0].Action != "Restore database" {
		t.Fatal("restore audit event missing")
	}
}

func TestDeletedProviderStateIsNotMisclassifiedAsStopped(t *testing.T) {
	if Normalize("deleted") != "UNKNOWN" || Normalize("deleting") != "UNKNOWN" {
		t.Fatal("deleted machines must not be represented as stopped")
	}
}

func TestCreateSSHConnectionUsesAccountAPIKeyAndIdempotency(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/machines/m_test/connections" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("X-API-Key") != "workspace-key" {
			t.Errorf("wrong account key: %q", r.Header.Get("X-API-Key"))
		}
		if r.Header.Get("Idempotency-Key") != "connection-idem" {
			t.Errorf("missing idempotency key")
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["publicKey"] != "ssh-ed25519 AAAATEST account" {
			t.Errorf("wrong public key body: %#v", body)
		}
		if body["ttlSeconds"] != float64(SSHCertificateTTLSeconds) {
			t.Errorf("SSH certificate TTL must request 24 hours (%d seconds), got %#v", SSHCertificateTTLSeconds, body["ttlSeconds"])
		}
		w.WriteHeader(http.StatusCreated)
		response := fmt.Sprintf(`{"id":"cn_1","machineId":"m_test","transport":"ssh","host":"api.instabox.sh","port":2222,"username":"m_test","certificate":"ssh-ed25519-cert-v01@openssh.com AAAACERT","expiresAt":%q,"hostTrust":{"type":"ca","publicKey":"ssh-ed25519 AAAACA","principals":["api.instabox.sh"]}}`, time.Now().UTC().Add(24*time.Hour).Format(time.RFC3339))
		_, _ = w.Write([]byte(response))
	}))
	defer srv.Close()
	api := NewAPI()
	api.base = srv.URL + "/v1"
	conn, err := api.CreateSSHConnection("workspace-key", "m_test", "ssh-ed25519 AAAATEST account", "connection-idem")
	if err != nil {
		t.Fatal(err)
	}
	if conn.ID != "cn_1" || conn.Host != "api.instabox.sh" || conn.Port != 2222 || conn.HostTrust.Type != "ca" {
		t.Fatalf("unexpected connection: %+v", conn)
	}
}

func TestDailyScheduleTimezoneAndDSTGap(t *testing.T) {
	loc, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Fatal(err)
	}
	// The 02:30 local time does not exist on the 2026 spring-forward day.
	after := time.Date(2026, 3, 8, 0, 0, 0, 0, loc)
	next, err := NextScheduledOccurrence(after, "DAILY", "America/Los_Angeles", "02:30", nil)
	if err != nil {
		t.Fatal(err)
	}
	local := next.In(loc)
	if local.Year() != 2026 || local.Month() != time.March || local.Day() != 9 || local.Hour() != 2 || local.Minute() != 30 {
		t.Fatalf("nonexistent DST time should be skipped to next day, got %s", local)
	}
}

func TestWeeklyScheduleAndWeekdayParser(t *testing.T) {
	days, err := ParseWeekdays("MON, WED, FRI")
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != 3 || days[0] != time.Monday || days[1] != time.Wednesday || days[2] != time.Friday {
		t.Fatalf("unexpected weekdays: %v", days)
	}
	after := time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC) // Sunday
	next, err := NextScheduledOccurrence(after, "WEEKLY", "UTC", "09:15", days)
	if err != nil {
		t.Fatal(err)
	}
	if next.Weekday() != time.Monday || next.Hour() != 9 || next.Minute() != 15 {
		t.Fatalf("unexpected next weekly occurrence: %s", next)
	}
	if _, err := ParseWeekdays("MON,FUNDAY"); err == nil {
		t.Fatal("invalid weekday accepted")
	}
}

func TestFallBackRepeatedWallTimeUsesFirstOccurrenceOnly(t *testing.T) {
	loc, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Fatal(err)
	}
	before := time.Date(2026, 11, 1, 0, 30, 0, 0, loc)
	first, err := NextScheduledOccurrence(before, "DAILY", "America/Los_Angeles", "01:30", nil)
	if err != nil {
		t.Fatal(err)
	}
	if first.UTC().Format(time.RFC3339) != "2026-11-01T08:30:00Z" {
		t.Fatalf("expected first 01:30 occurrence, got %s", first)
	}
	afterFirst := first.Add(time.Minute)
	nextDay, err := NextScheduledOccurrence(afterFirst, "DAILY", "America/Los_Angeles", "01:30", nil)
	if err != nil {
		t.Fatal(err)
	}
	if nextDay.In(loc).Day() != 2 || nextDay.In(loc).Hour() != 1 || nextDay.In(loc).Minute() != 30 {
		t.Fatalf("scheduler repeated fall-back wall time twice: %s", nextDay.In(loc))
	}
}

func TestScheduleRecurringPersistsNextRun(t *testing.T) {
	store := &memStore{}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	mid := addDemoFixture(t, e)
	if err := e.ScheduleRecurring(mid, "Pause", "DAILY", "UTC", "23:59", nil); err != nil {
		t.Fatal(err)
	}
	state, _ := e.Snapshot()
	if len(state.Tasks) != 1 || !state.Tasks[0].Enabled || state.Tasks[0].Recurrence != "DAILY" || state.Tasks[0].TimeZone != "UTC" || state.Tasks[0].LocalTime != "23:59" || state.Tasks[0].At.IsZero() {
		t.Fatalf("recurring schedule not persisted: %+v", state.Tasks)
	}
}

func TestMetricsUsesSelectedWorkspaceKeyAndSince(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/machines/m_1/metrics" {
			t.Errorf("unexpected metrics request: %s %s", r.Method, r.URL.String())
		}
		if r.Header.Get("X-API-Key") != "workspace-key" {
			t.Errorf("wrong workspace API key: %q", r.Header.Get("X-API-Key"))
		}
		if r.URL.Query().Get("since") != "2026-12-13T00:00:00Z" {
			t.Errorf("wrong since query: %q", r.URL.Query().Get("since"))
		}
		_, _ = w.Write([]byte(`{"samples":[{"timestamp":"2026-12-13T00:00:00Z","cpuPercent":12.5,"memoryUsedBytes":1048576}]}`))
	}))
	defer srv.Close()
	api := NewAPI()
	api.base = srv.URL + "/v1"
	raw, err := api.Metrics("workspace-key", "m_1", time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "cpuPercent") {
		t.Fatalf("unexpected metrics payload: %s", raw)
	}
}

func TestMetricsContextCancelsInFlightProviderRead(t *testing.T) {
	entered := make(chan struct{})
	requestDone := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		<-r.Context().Done()
		close(requestDone)
	}))
	defer srv.Close()
	api := NewAPI()
	api.base = srv.URL + "/v1"
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() {
		_, err := api.MetricsContext(ctx, "workspace-key", "m_1", time.Now().Add(-time.Hour))
		result <- err
	}()
	<-entered
	cancel()
	select {
	case <-requestDone:
	case <-time.After(2 * time.Second):
		t.Fatal("provider request was not cancelled")
	}
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context cancellation, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("metrics call did not return after cancellation")
	}
}

func TestRecurringTaskReschedulesAfterDueRun(t *testing.T) {
	store := &memStore{}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	mid := addDemoFixture(t, e)
	if err := e.ScheduleRecurring(mid, "Pause", "DAILY", "UTC", "00:00", nil); err != nil {
		t.Fatal(err)
	}
	e.mu.Lock()
	e.st.Tasks[0].At = time.Now().UTC().Add(-10 * time.Second)
	e.mu.Unlock()
	now := time.Now().UTC()
	e.Tick(now)
	state, _ := e.Snapshot()
	if len(state.Tasks) != 1 || !state.Tasks[0].Enabled || state.Tasks[0].Runs != 1 || !state.Tasks[0].At.After(now) {
		t.Fatalf("recurring task did not advance after run: %+v", state.Tasks)
	}
	machine, ok := Find(state, mid)
	if !ok || machine.State != "PAUSED" {
		t.Fatalf("scheduled action was not applied: %+v", machine)
	}
}

func TestWorkspaceUsageUsesWorkspaceScopedKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/usage" {
			t.Errorf("unexpected usage request: %s %s", r.Method, r.URL.String())
		}
		if r.Header.Get("X-API-Key") != "workspace-b-key" {
			t.Errorf("usage used wrong workspace key: %q", r.Header.Get("X-API-Key"))
		}
		_, _ = w.Write([]byte(`{"machines":3,"snapshots":2,"storedBytes":1048576,"limits":{"maxMachines":10,"maxSnapshots":20}}`))
	}))
	defer srv.Close()
	api := NewAPI()
	api.base = srv.URL + "/v1"
	raw, err := api.Usage("workspace-b-key")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "storedBytes") {
		t.Fatalf("unexpected usage payload: %s", raw)
	}
}

func TestProviderCooldownFieldsAreReadFromMachineResponse(t *testing.T) {
	var top RemoteMachine
	if err := json.Unmarshal([]byte(`{"id":"m1","name":"box","state":"suspended","cooldownUntil":"2026-12-13T04:00:00Z","maxRunMinutes":120}`), &top); err != nil {
		t.Fatal(err)
	}
	if top.ProviderCooldownUntil().Format(time.RFC3339) != "2026-12-13T04:00:00Z" || top.ProviderMaxRunMinutes() != 120 {
		t.Fatalf("top-level provider cooldown fields not decoded: %+v", top)
	}
	var nested RemoteMachine
	if err := json.Unmarshal([]byte(`{"id":"m2","name":"box2","state":"suspended","runtime":{"cooldownUntil":"2026-12-13T05:00:00Z","maxRunMinutes":180}}`), &nested); err != nil {
		t.Fatal(err)
	}
	if nested.ProviderCooldownUntil().Format(time.RFC3339) != "2026-12-13T05:00:00Z" || nested.ProviderMaxRunMinutes() != 180 {
		t.Fatalf("nested provider cooldown fields not decoded: %+v", nested)
	}
}

func TestMachineCooldownAPIErrorParsesExpiryAndRetryAfter(t *testing.T) {
	until := time.Now().UTC().Add(4 * time.Minute).Truncate(time.Second)
	body, _ := json.Marshal(map[string]any{"error": map[string]any{
		"code": "machine_cooldown", "message": "machine is cooling down",
		"retryAfterSeconds": 240, "cooldownUntil": until.Format(time.RFC3339),
	}})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write(body)
	}))
	defer srv.Close()
	a := NewAPI()
	a.base = srv.URL
	err := a.request("fake", http.MethodGet, "/machines/m1", nil, "", nil)
	var ae *APIError
	if !errors.As(err, &ae) || ae.Code != "machine_cooldown" {
		t.Fatalf("expected machine_cooldown APIError, got %v", err)
	}
	if ae.CooldownUntil.IsZero() || ae.CooldownUntil.Sub(until) > time.Second || ae.RetryAfter < 239*time.Second {
		t.Fatalf("cooldown metadata not preserved: %+v", ae)
	}
}

func TestCooldownTickNotifiesOnceAndQueuesOneShotSSH(t *testing.T) {
	now := time.Now().UTC()
	store := &memStore{s: State{
		Poll:     15,
		Accounts: []Account{{ID: "acct-cool", Name: "Production", Enabled: true, Health: "Connected"}},
		Machines: []Machine{{ID: "acct-cool/m1", ProviderID: "m1", Account: "acct-cool", Name: "production-box", State: "PAUSED", SSHAlias: "myvps1", CooldownUntil: now.Add(-time.Second), AutoReconnectSSH: true}},
	}}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	e.Tick(now)
	s, _ := e.Snapshot()
	m, ok := Find(s, "acct-cool/m1")
	if !ok || m.CooldownNotifiedAt.IsZero() || !m.CooldownNotificationPending || !m.SSHReconnectReady || m.AutoReconnectSSH {
		t.Fatalf("cooldown completion did not notify and queue one-shot SSH: %+v", m)
	}
	if len(e.PendingSSHReconnects()) != 1 || len(e.PendingCooldownNotifications()) != 1 {
		t.Fatal("pending cooldown actions not exposed to UI")
	}
	if err := e.MarkSSHReconnectLaunched(m.ID, true, "ssh myvps1"); err != nil {
		t.Fatal(err)
	}
	if err := e.MarkCooldownNotificationDelivered(m.ID); err != nil {
		t.Fatal(err)
	}
	e.Tick(now.Add(2 * time.Second))
	s, _ = e.Snapshot()
	m, _ = Find(s, "acct-cool/m1")
	if m.SSHReconnectReady || m.CooldownNotificationPending {
		t.Fatal("cooldown notification or SSH launch was repeated")
	}
	count := 0
	for _, ev := range s.Events {
		if ev.Machine == m.Name && ev.Action == "Runtime cooldown" && strings.Contains(ev.Result, "COOLDOWN ENDED") {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("cooldown end event repeated %d times", count)
	}
}

func TestAutoSSHReconnectRequiresAliasConnectedAccountAndActiveCooldown(t *testing.T) {
	now := time.Now().UTC()
	store := &memStore{s: State{
		Poll:     15,
		Accounts: []Account{{ID: "acct-cool", Name: "Production", Enabled: true, Health: "Connected"}},
		Machines: []Machine{{ID: "acct-cool/m1", ProviderID: "m1", Account: "acct-cool", Name: "production-box", State: "PAUSED", CooldownUntil: now.Add(time.Minute)}},
	}}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	e.mu.Lock()
	e.keys["acct-cool"] = "fake"
	e.mu.Unlock()
	if err := e.SetAutoReconnectSSH("acct-cool/m1", true); err == nil || !strings.Contains(err.Error(), "SSH alias") {
		t.Fatalf("auto reconnect should require an alias: %v", err)
	}
	if err := e.SetSSHAlias("acct-cool/m1", "myvps1"); err != nil {
		t.Fatal(err)
	}
	if err := e.SetAutoReconnectSSH("acct-cool/m1", true); err != nil {
		t.Fatal(err)
	}
	s, _ := e.Snapshot()
	m, _ := Find(s, "acct-cool/m1")
	if !m.AutoReconnectSSH {
		t.Fatal("one-shot auto reconnect was not persisted")
	}
	if err := e.SetAutoReconnectSSH("acct-cool/m1", false); err != nil {
		t.Fatal(err)
	}
	s, _ = e.Snapshot()
	m, _ = Find(s, "acct-cool/m1")
	if m.AutoReconnectSSH || m.SSHReconnectReady {
		t.Fatal("user cancellation did not clear queued reconnect")
	}
}

func TestResumeIsBlockedWhileProviderCooldownActive(t *testing.T) {
	now := time.Now().UTC()
	store := &memStore{s: State{
		Poll:     15,
		Accounts: []Account{{ID: "acct-cool", Name: "Production", Enabled: true, Health: "Connected"}},
		Machines: []Machine{{ID: "acct-cool/m1", ProviderID: "m1", Account: "acct-cool", Name: "production-box", State: "PAUSED", Seen: now, CooldownUntil: now.Add(3 * time.Minute)}},
	}}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	e.SetLiveWritesEnabled(true)
	e.mu.Lock()
	e.keys["acct-cool"] = "fake"
	if i := machineIndex(&e.st, "acct-cool/m1"); i >= 0 {
		e.st.Machines[i].Uncertain = false
	}
	e.mu.Unlock()
	if err := e.QueueAction("acct-cool/m1", "Resume"); err == nil || !strings.Contains(err.Error(), "cooldown is active") {
		t.Fatalf("resume should be blocked by provider cooldown, got %v", err)
	}
}

func TestCooldownRemainingFormatting(t *testing.T) {
	cases := map[time.Duration]string{
		0: "00:00", 59 * time.Second: "00:59", 61 * time.Second: "01:01",
		61 * time.Minute: "01:01:00", 2*time.Hour + 3*time.Minute + 4*time.Second: "02:03:04",
	}
	for input, want := range cases {
		if got := CooldownRemaining(input); got != want {
			t.Fatalf("CooldownRemaining(%v) = %q, want %q", input, got, want)
		}
	}
}

func TestAutoSSHReconnectCanBeArmedBeforeNextCooldown(t *testing.T) {
	now := time.Now().UTC()
	store := &memStore{s: State{
		Poll:     15,
		Accounts: []Account{{ID: "acct-arm", Name: "Workspace", Enabled: true, Health: "Connected"}},
		Machines: []Machine{{ID: "acct-arm/m1", ProviderID: "m1", Account: "acct-arm", Name: "box", State: "RUNNING", SSHAlias: "myvps1"}},
	}}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	e.mu.Lock()
	e.keys["acct-arm"] = "fake"
	e.mu.Unlock()
	if err := e.SetAutoReconnectSSH("acct-arm/m1", true); err != nil {
		t.Fatal(err)
	}
	s, _ := e.Snapshot()
	m, _ := Find(s, "acct-arm/m1")
	if !m.AutoReconnectSSH || !m.CooldownUntil.IsZero() {
		t.Fatalf("auto-connect should be armed for the next provider cooldown without inventing one: %+v", m)
	}
	// The provider later reports a real cooldown; the existing one-shot arm is retained.
	applyInventory(&s, "acct-arm", []RemoteMachine{{ID: "m1", Name: "box", State: "suspended", CooldownUntil: now.Add(time.Minute)}}, now)
	m, _ = Find(s, "acct-arm/m1")
	if !m.AutoReconnectSSH || !m.CooldownUntil.After(now) {
		t.Fatalf("provider cooldown did not retain the one-shot arm: %+v", m)
	}
}

func TestApplyInventorySurfacesProviderCooldown(t *testing.T) {
	now := time.Now().UTC()
	until := now.Add(12 * time.Minute).Truncate(time.Second)
	s := State{Accounts: []Account{{ID: "acct", Name: "Workspace", Enabled: true}}}
	applyInventory(&s, "acct", []RemoteMachine{{ID: "m1", Name: "box", State: "suspended", CooldownUntil: until, MaxRunMinutes: 120}}, now)
	m, ok := Find(s, "acct/m1")
	if !ok || !m.CooldownUntil.Equal(until) || m.MaxRunMinutes != 120 || !m.CooldownNotificationPending {
		t.Fatalf("provider cooldown wasn't surfaced in local state: %+v", m)
	}
}

func TestResumeCooldownResponseIsPersistedAsProviderCooldown(t *testing.T) {
	until := time.Now().UTC().Add(2 * time.Minute).Truncate(time.Second)
	var resumeCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/me":
			_, _ = w.Write([]byte(`{"orgId":"org-cooldown"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/v1/machines":
			_, _ = w.Write([]byte(`{"machines":[{"id":"m_cool","name":"cooldown-box","state":"suspended"}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/v1/machines/m_cool":
			_, _ = w.Write([]byte(`{"id":"m_cool","name":"cooldown-box","state":"suspended"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v1/machines/m_cool/resume":
			resumeCalls.Add(1)
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"error":{"code":"machine_cooldown","message":"maximum run cooldown","retryAfterSeconds":120,"cooldownUntil":"` + until.Format(time.RFC3339) + `"}}`))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.String())
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	store := &memStore{}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	e.SetLiveWritesEnabled(true)
	e.api.base = srv.URL + "/v1"
	if err := e.Connect("Cooldown test", "cooldown-key"); err != nil {
		t.Fatal(err)
	}
	mid := keyID("cooldown-key") + "/m_cool"
	if err := e.QueueAction(mid, "Resume"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		s, _ := e.Snapshot()
		if len(s.Operations) > 0 && s.Operations[0].State == "COOLDOWN" {
			m, _ := Find(s, mid)
			if !m.CooldownUntil.Equal(until) {
				t.Fatalf("machine cooldown expiry not persisted: got %v want %v", m.CooldownUntil, until)
			}
			if resumeCalls.Load() != 1 {
				t.Fatalf("resume request count = %d, want 1", resumeCalls.Load())
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	s, _ := e.Snapshot()
	t.Fatalf("resume cooldown was not surfaced: operations=%+v machines=%+v", s.Operations, s.Machines)
}

func TestPortableSnapshotAndRestoreAcrossUserProfiles(t *testing.T) {
	oldHome := t.TempDir()
	t.Setenv("HOME", oldHome)
	t.Setenv("USERPROFILE", oldHome)
	secret := "portable-backup-test-api-key"
	aid := keyID(secret)
	state := State{
		Poll: 30, Light: true, AutomationPaused: true,
		UpdateManifestURL: "https://updates.example.test/manifest.json",
		Notifications:     NotificationRules{CooldownStart: true, CooldownWarning: true, CooldownEnd: true, OperationSuccess: true, OperationFailure: true, AccountDegraded: true, CertificateExpiry: true, WarningMinutes: 15, QuietHoursEnabled: true, QuietStart: "22:00", QuietEnd: "07:00", TimeZone: "Asia/Taipei"},
		Accounts:          []Account{{ID: aid, Name: "Production", Workspace: "workspace-1", Enabled: true}},
		Groups:            []Group{{ID: "group-prod", Name: "Production", Color: "indigo"}},
		Machines:          []Machine{{ID: aid + "/machine-1", ProviderID: "machine-1", Account: aid, Name: "prod-web", State: "RUNNING", GroupID: "group-prod", Tags: []string{"critical", "web"}, Favorite: true, SSHAlias: "myvps1", SSHHost: "ssh.instabox.sh", SSHPort: 22, SSHUsername: "workspace-user", AutoReconnectSSH: true, SSHReconnectReady: true, CooldownNotificationPending: true, Sessions: []Session{{Start: time.Now().Add(-time.Hour), End: time.Now(), Source: "provider", Confidence: "OBSERVED"}}}},
		SavedViews:        []SavedView{{ID: "view-prod", Name: "Production critical", AccountID: aid, GroupID: "group-prod", Tag: "critical", FavoritesOnly: true, StateFilter: "RUNNING"}},
		Tasks:             []Task{{ID: "task-1", Machine: aid + "/machine-1", Action: "Pause", Enabled: true, Recurrence: "DAILY", TimeZone: "Asia/Taipei", LocalTime: "23:00"}},
	}
	store := &memCredentialStore{memStore: &memStore{s: state}, creds: map[string]string{aid: secret}}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	privatePath, err := accountSSHKeyPath(aid)
	if err != nil {
		t.Fatal(err)
	}
	private := "-----BEGIN OPENSSH PRIVATE KEY-----\nfake-private-material\n-----END OPENSSH PRIVATE KEY-----\n"
	public := "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIFakePublicKeyForPortableBackup test\n"
	if err := os.WriteFile(privatePath, []byte(private), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(privatePath+".pub", []byte(public), 0600); err != nil {
		t.Fatal(err)
	}
	e.SetLiveWritesEnabled(true)
	snapshot, err := e.ExportPortableSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Credentials[aid] != secret || string(snapshot.SSHKeys[aid].Private) != private || len(snapshot.State.Tasks) != 1 || len(snapshot.State.Machines) != 1 {
		t.Fatal("portable snapshot omitted account credentials, SSH key or settings")
	}
	e.Close()

	newHome := t.TempDir()
	t.Setenv("HOME", newHome)
	t.Setenv("USERPROFILE", newHome)
	destination := &memCredentialStore{memStore: &memStore{}, creds: map[string]string{}}
	restored, err := New(destination)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	if err := restored.RestorePortableSnapshot(snapshot); err != nil {
		t.Fatal(err)
	}
	got, _ := restored.Snapshot()
	if len(got.Accounts) != 1 || len(got.Machines) != 1 || len(got.Tasks) != 1 || len(got.Groups) != 1 || len(got.SavedViews) != 1 || got.Poll != 30 || !got.Light || !got.AutomationPaused || !got.Notifications.QuietHoursEnabled || got.UpdateManifestURL != "https://updates.example.test/manifest.json" {
		t.Fatalf("settings were not restored: %+v", got)
	}
	if got.Machines[0].SSHAlias != "myvps1" || !got.Machines[0].Uncertain || got.Machines[0].SSHPrivateKeyPath == privatePath || got.Machines[0].AutoReconnectSSH || got.Machines[0].SSHReconnectReady || got.Machines[0].CooldownNotificationPending || got.Machines[0].GroupID != "group-prod" || !got.Machines[0].Favorite || len(got.Machines[0].Tags) != 2 {
		t.Fatalf("SSH alias/path or provider uncertainty not restored safely: %+v", got.Machines[0])
	}
	if destination.creds[aid] != secret {
		t.Fatal("API credential was not restored")
	}
	if restored.LiveWritesEnabled() {
		t.Fatal("restore must reset session live-write authorization")
	}
	restoredPrivate, err := os.ReadFile(got.Machines[0].SSHPrivateKeyPath)
	if err != nil || string(restoredPrivate) != private {
		t.Fatalf("SSH private key not restored: %v", err)
	}
}

func TestPortableSnapshotRequiresEveryAccountCredential(t *testing.T) {
	secret := "missing-credential-api-key"
	aid := keyID(secret)
	store := &memCredentialStore{memStore: &memStore{s: State{Poll: 15, Accounts: []Account{{ID: aid, Name: "Missing", Enabled: true}}}}, creds: map[string]string{}}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if _, err := e.ExportPortableSnapshot(); err == nil || !strings.Contains(err.Error(), "reconnect") {
		t.Fatalf("expected incomplete credential export to fail, got %v", err)
	}
}

func newReconcileTestEngine(t *testing.T, handler http.HandlerFunc, op Operation) (*Engine, string, string) {
	t.Helper()
	key := "reconcile-test-key"
	aid := keyID(key)
	store := &memCredentialStore{
		memStore: &memStore{s: State{
			Poll:     15,
			Accounts: []Account{{ID: aid, Name: "Test workspace", Enabled: true, Health: "Connected"}},
			Machines: []Machine{{ID: aid + "/m1", ProviderID: "m1", Account: aid, Name: "test-vps", State: "RUNNING"}},
		}},
		creds: map[string]string{aid: key},
	}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	<-e.recoveryDone
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	e.api.base = srv.URL + "/v1"
	if op.ID != "" {
		op.AccountID = aid
		op.MachineID = aid + "/m1"
		op.ProviderMachineID = "m1"
		if op.CreatedAt.IsZero() {
			op.CreatedAt = time.Now().Add(-time.Minute)
		}
		if op.UpdatedAt.IsZero() {
			op.UpdatedAt = time.Now()
		}
		e.mu.Lock()
		if err := e.change(func(s *State) error { s.Operations = append(s.Operations, op); return nil }); err != nil {
			e.mu.Unlock()
			e.Close()
			t.Fatal(err)
		}
		e.mu.Unlock()
	}
	t.Cleanup(e.Close)
	return e, aid, key
}

func waitForOperationState(t *testing.T, e *Engine, opID, want string) Operation {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s, _ := e.Snapshot()
		for _, op := range s.Operations {
			if op.ID == opID && op.State == want {
				return op
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	s, _ := e.Snapshot()
	t.Fatalf("operation %s did not reach %s: %+v", opID, want, s.Operations)
	return Operation{}
}

func TestReconcileAmbiguousSubmissionNeverReplaysLifecyclePOST(t *testing.T) {
	var posts atomic.Int32
	e, _, _ := newReconcileTestEngine(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posts.Add(1)
			t.Errorf("ambiguous operation must never be replayed: %s", r.URL.Path)
			w.WriteHeader(202)
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/v1/machines/m1" {
			w.Write([]byte(`{"id":"m1","name":"test-vps","state":"running"}`))
			return
		}
		http.NotFound(w, r)
	}, Operation{ID: "op-ambiguous", Action: "Pause", State: "RECONCILIATION_REQUIRED", IdempotencyKey: "same-idempotency-key", SubmissionPhaseKnown: true, SubmissionAttempted: true})
	if err := e.ReconcileOperation("op-ambiguous"); err != nil {
		t.Fatal(err)
	}
	waitForOperationState(t, e, "op-ambiguous", "RECONCILIATION_REQUIRED")
	if posts.Load() != 0 {
		t.Fatalf("lifecycle POST count=%d, want 0", posts.Load())
	}
}

func TestReconcileAmbiguousSubmissionCompletesFromProviderTargetState(t *testing.T) {
	var posts atomic.Int32
	e, _, _ := newReconcileTestEngine(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posts.Add(1)
			t.Errorf("reconciliation unexpectedly sent POST")
		}
		if r.Method == http.MethodGet && r.URL.Path == "/v1/machines/m1" {
			w.Write([]byte(`{"id":"m1","name":"test-vps","state":"suspended"}`))
			return
		}
		http.NotFound(w, r)
	}, Operation{ID: "op-target", Action: "Pause", State: "INTERRUPTED", IdempotencyKey: "idem", SubmissionPhaseKnown: true, SubmissionAttempted: true})
	if err := e.ReconcileOperation("op-target"); err != nil {
		t.Fatal(err)
	}
	waitForOperationState(t, e, "op-target", "SUCCEEDED")
	if posts.Load() != 0 {
		t.Fatalf("lifecycle POST count=%d, want 0", posts.Load())
	}
}

func TestReconcileTracksProviderOperationIDFromMachineDetails(t *testing.T) {
	var posts atomic.Int32
	e, _, _ := newReconcileTestEngine(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posts.Add(1)
			t.Errorf("reconciliation unexpectedly sent POST")
		}
		switch r.URL.Path {
		case "/v1/machines/m1":
			w.Write([]byte(`{"id":"m1","name":"test-vps","state":"suspended","operationId":"op-provider"}`))
		case "/v1/operations/op-provider":
			w.Write([]byte(`{"id":"op-provider","machineId":"m1","type":"suspend","state":"succeeded"}`))
		default:
			http.NotFound(w, r)
		}
	}, Operation{ID: "op-linked", Action: "Pause", State: "INTERRUPTED", SubmissionPhaseKnown: true, SubmissionAttempted: true})
	if err := e.ReconcileOperation("op-linked"); err != nil {
		t.Fatal(err)
	}
	waitForOperationState(t, e, "op-linked", "SUCCEEDED")
	s, _ := e.Snapshot()
	if s.Operations[0].ProviderID != "op-provider" {
		t.Fatalf("provider operation ID not recovered: %+v", s.Operations[0])
	}
	if posts.Load() != 0 {
		t.Fatalf("lifecycle POST count=%d, want 0", posts.Load())
	}
}

func TestResolveAmbiguousOperationAsNotAppliedRequiresFreshSourceState(t *testing.T) {
	e, _, _ := newReconcileTestEngine(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/v1/machines/m1" {
			w.Write([]byte(`{"id":"m1","name":"test-vps","state":"running"}`))
			return
		}
		http.NotFound(w, r)
	}, Operation{ID: "op-close", Action: "Pause", State: "RECONCILIATION_REQUIRED", SubmissionPhaseKnown: true, SubmissionAttempted: true})
	if err := e.ResolveOperation("op-close", "NOT_APPLIED"); err != nil {
		t.Fatal(err)
	}
	s, _ := e.Snapshot()
	if len(s.Operations) != 1 || s.Operations[0].State != "NOT_APPLIED" {
		t.Fatalf("operation was not closed: %+v", s.Operations)
	}
}

func TestWorkspaceRateLimitIsolatedAndBlocksWritesForOnlyThatWorkspace(t *testing.T) {
	keyA, keyB := "workspace-key-a", "workspace-key-b"
	aidA, aidB := keyID(keyA), keyID(keyB)
	state := State{Poll: 15,
		Accounts: []Account{{ID: aidA, Name: "A", Enabled: true}, {ID: aidB, Name: "B", Enabled: true}},
		Machines: []Machine{{ID: aidA + "/m1", ProviderID: "m1", Account: aidA, Name: "A VPS", State: "RUNNING"}, {ID: aidB + "/m1", ProviderID: "m1", Account: aidB, Name: "B VPS", State: "RUNNING"}},
	}
	store := &memCredentialStore{memStore: &memStore{s: state}, creds: map[string]string{aidA: keyA, aidB: keyB}}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	e.recordAccountAPIError(aidA, &APIError{Status: 429, Code: "rate_limited", RetryAfter: 45 * time.Second})
	if _, err := e.credentialForSubmission(aidA); err == nil || !strings.Contains(err.Error(), "rate limit") {
		t.Fatalf("workspace A write was not blocked: %v", err)
	}
	if key, err := e.credentialForSubmission(aidB); err != nil || key != keyB {
		t.Fatalf("workspace B was incorrectly throttled: key=%q err=%v", key, err)
	}
	s, _ := e.Snapshot()
	if !s.Accounts[0].RateLimitedUntil.After(time.Now()) || !s.Accounts[1].RateLimitedUntil.IsZero() {
		t.Fatalf("rate limit was not isolated by workspace: %+v", s.Accounts)
	}
}

func TestStartupRecoveryUsesReadOnlyCheckForAmbiguousLegacySubmission(t *testing.T) {
	var posts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posts.Add(1)
			t.Errorf("startup recovery replayed an ambiguous lifecycle POST")
		}
		if r.Method == http.MethodGet && r.URL.Path == "/v1/machines/m1" {
			w.Write([]byte(`{"id":"m1","name":"startup-vps","state":"running"}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	key := "startup-recovery-key"
	aid := keyID(key)
	store := &memCredentialStore{memStore: &memStore{s: State{Poll: 15,
		Accounts:   []Account{{ID: aid, Name: "Startup workspace", Enabled: true}},
		Machines:   []Machine{{ID: aid + "/m1", ProviderID: "m1", Account: aid, Name: "startup-vps", State: "RUNNING"}},
		Operations: []Operation{{ID: "legacy-ambiguous", AccountID: aid, MachineID: aid + "/m1", ProviderMachineID: "m1", Action: "Pause", State: "SUBMITTING", IdempotencyKey: "old-idem", SubmissionPhaseKnown: true, SubmissionAttempted: true}},
	}}, creds: map[string]string{aid: key}}
	api := NewAPI()
	api.base = server.URL + "/v1"
	e, err := NewWithAPI(store, api)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	waitForOperationState(t, e, "legacy-ambiguous", "RECONCILIATION_REQUIRED")
	if posts.Load() != 0 {
		t.Fatalf("startup recovery sent %d lifecycle POSTs, want 0", posts.Load())
	}
}

func TestStartupRecoveryNeverSubmitsPendingLifecycleCommandsAutomatically(t *testing.T) {
	var posts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posts.Add(1)
			t.Errorf("startup must never submit a lifecycle command")
		}
		if r.Method == http.MethodGet && r.URL.Path == "/v1/machines/m1" {
			w.Write([]byte(`{"id":"m1","name":"startup-vps","state":"running"}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	key := "startup-safe-key"
	aid := keyID(key)
	store := &memCredentialStore{memStore: &memStore{s: State{Poll: 15,
		Accounts:   []Account{{ID: aid, Name: "Startup workspace", Enabled: true}},
		Machines:   []Machine{{ID: aid + "/m1", ProviderID: "m1", Account: aid, Name: "startup-vps", State: "RUNNING"}},
		Operations: []Operation{{ID: "not-yet-submitted", AccountID: aid, MachineID: aid + "/m1", ProviderMachineID: "m1", Action: "Pause", State: "VALIDATING", IdempotencyKey: "fresh-idem", SubmissionPhaseKnown: true, SubmissionAttempted: false}},
	}}, creds: map[string]string{aid: key}}
	api := NewAPI()
	api.base = server.URL + "/v1"
	e, err := NewWithAPI(store, api)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	waitForOperationState(t, e, "not-yet-submitted", "RECONCILIATION_REQUIRED")
	if posts.Load() != 0 {
		t.Fatalf("startup sent %d lifecycle POSTs, want 0", posts.Load())
	}
}

type failingRestoreCredentialStore struct {
	*memCredentialStore
	failSave bool
}

func (s *failingRestoreCredentialStore) Save(state State) error {
	if s.failSave {
		return fmt.Errorf("injected persistence failure")
	}
	return s.memCredentialStore.Save(state)
}

func TestPortableRestoreRollsBackCredentialsAndSSHFilesWhenDatabaseCommitFails(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	oldKey := "existing-workspace-key"
	oldID := keyID(oldKey)
	store := &failingRestoreCredentialStore{memCredentialStore: &memCredentialStore{
		memStore: &memStore{s: State{Poll: 15, Accounts: []Account{{ID: oldID, Name: "Existing", Enabled: true}}}},
		creds:    map[string]string{oldID: oldKey},
	}}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	<-e.recoveryDone
	defer e.Close()
	newKey := "imported-workspace-key"
	newID := keyID(newKey)
	private := []byte("-----BEGIN OPENSSH PRIVATE KEY-----\nfixture\n-----END OPENSSH PRIVATE KEY-----\n")
	public := []byte("ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIFixtureKey imported\n")
	snapshot := PortableSnapshot{
		State:       State{Poll: 30, Accounts: []Account{{ID: newID, Name: "Imported", Enabled: true}}, Machines: []Machine{{ID: newID + "/m1", ProviderID: "m1", Account: newID, Name: "imported-vps", State: "RUNNING", SSHAlias: "imported-vps"}}},
		Credentials: map[string]string{newID: newKey},
		SSHKeys:     map[string]SSHKeyMaterial{newID: {Private: private, Public: public}},
	}
	newPrivatePath, err := accountSSHKeyPath(newID)
	if err != nil {
		t.Fatal(err)
	}
	priorPrivate := "-----BEGIN OPENSSH PRIVATE KEY-----\nold-private\n-----END OPENSSH PRIVATE KEY-----\n"
	priorPublic := "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOldPublicKey old\n"
	if err := writeSSHMaterial(newPrivatePath, priorPrivate); err != nil {
		t.Fatal(err)
	}
	if err := writeSSHMaterial(newPrivatePath+".pub", priorPublic); err != nil {
		t.Fatal(err)
	}
	store.failSave = true
	if err := e.RestorePortableSnapshot(snapshot); err == nil {
		t.Fatal("injected database commit failure was not returned")
	}
	if store.creds[oldID] != oldKey {
		t.Fatalf("old API credential was not restored: %q", store.creds[oldID])
	}
	if _, exists := store.creds[newID]; exists {
		t.Fatal("new API credential remained after failed restore")
	}
	if e.keys[oldID] != oldKey {
		t.Fatal("in-memory credential changed after failed restore")
	}
	if got, err := os.ReadFile(newPrivatePath); err != nil || string(got) != strings.TrimSpace(priorPrivate)+"\n" {
		t.Fatalf("prior SSH private key file was not restored: %q err=%v", got, err)
	}
	if got, err := os.ReadFile(newPrivatePath + ".pub"); err != nil || string(got) != strings.TrimSpace(priorPublic)+"\n" {
		t.Fatalf("prior SSH public key file was not restored: %q err=%v", got, err)
	}
	state, _ := e.Snapshot()
	if len(state.Accounts) != 1 || state.Accounts[0].ID != oldID {
		t.Fatalf("database state changed despite failed restore: %+v", state.Accounts)
	}
}

func TestMachineCooldownDoesNotThrottleEntireWorkspace(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		w.Write([]byte(`{"error":{"code":"machine_cooldown","message":"machine cooldown","retryAfterSeconds":60,"cooldownUntil":"2026-12-13T12:00:00Z"}}`))
	}))
	defer srv.Close()
	a := NewAPI()
	a.base = srv.URL + "/v1"
	var out any
	err := a.request("workspace-key", http.MethodGet, "/machine", nil, "", &out)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != "machine_cooldown" {
		t.Fatalf("expected machine cooldown API error, got %v", err)
	}
	if !a.RateLimitUntil("workspace-key").IsZero() {
		t.Fatal("machine-specific cooldown incorrectly throttled the whole workspace")
	}
}

func TestTickAutomaticallyRenewsSSHCertificateBeforeExpiryAndPreservesAlias(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0700); err != nil {
		t.Fatal(err)
	}
	privatePath := filepath.Join(sshDir, "instabox-account.key")
	if err := os.WriteFile(privatePath, []byte("PRIVATE KEY PLACEHOLDER"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(privatePath+".pub", []byte("ssh-ed25519 AAAATEST account\n"), 0600); err != nil {
		t.Fatal(err)
	}
	certPath := privatePath + "-cert.pub"
	if err := os.WriteFile(certPath, []byte("old certificate\n"), 0600); err != nil {
		t.Fatal(err)
	}
	knownHosts := filepath.Join(sshDir, "known_hosts")

	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/machines/m_test/connections" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("X-API-Key") != "workspace-key" {
			t.Fatal("wrong account API key")
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["ttlSeconds"] != float64(SSHCertificateTTLSeconds) {
			t.Fatalf("unexpected SSH TTL: %#v", body["ttlSeconds"])
		}
		requests.Add(1)
		w.WriteHeader(http.StatusCreated)
		_, _ = fmt.Fprintf(w, `{"id":"cn_auto","machineId":"m_test","transport":"ssh","host":"api.instabox.sh","port":2222,"username":"m_test","certificate":"ssh-ed25519-cert-v01@openssh.com AAAANEWCERT","expiresAt":%q,"hostTrust":{"type":"ca","publicKey":"ssh-ed25519 AAAACA","principals":["api.instabox.sh"]}}`, time.Now().UTC().Add(24*time.Hour).Format(time.RFC3339))
	}))
	defer srv.Close()
	api := NewAPI()
	api.base = srv.URL + "/v1"
	now := time.Now().UTC()
	store := &memStore{s: State{Poll: 15, Accounts: []Account{{ID: "account", Name: "Production", Enabled: true, Next: now.Add(24 * time.Hour)}}, Machines: []Machine{{ID: "account/m_test", ProviderID: "m_test", Account: "account", Name: "production-vps", State: "RUNNING", Seen: now, SSHAlias: "myvps1", SSHPrivateKeyPath: privatePath, SSHCertificatePath: certPath, SSHKnownHostsPath: knownHosts, SSHCertificateExpiresAt: now.Add(time.Hour)}}}}
	e, err := NewWithAPI(store, api)
	if err != nil {
		t.Fatal(err)
	}
	e.mu.Lock()
	e.keys["account"] = "workspace-key"
	if i := machineIndex(&e.st, "account/m_test"); i >= 0 {
		e.st.Machines[i].Uncertain = false
		e.st.Machines[i].Seen = now
	}
	e.mu.Unlock()
	e.Tick(now)
	defer e.Close()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		state, _ := e.Snapshot()
		m, _ := Find(state, "account/m_test")
		if m.SSHCertificateExpiresAt.After(time.Now().Add(23 * time.Hour)) {
			if m.SSHAlias != "myvps1" {
				t.Fatalf("SSH alias changed during renewal: %q", m.SSHAlias)
			}
			if requests.Load() != 1 {
				t.Fatalf("certificate requests=%d, want 1", requests.Load())
			}
			cfg, err := os.ReadFile(filepath.Join(sshDir, "config"))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(cfg), "Host myvps1") || !strings.Contains(string(cfg), "CertificateFile") {
				t.Fatalf("managed SSH alias was not refreshed: %s", cfg)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("SSH certificate did not renew automatically; requests=%d", requests.Load())
}

func TestRemoteDesktopUsesProviderAPIAndNeverChangesLifecycle(t *testing.T) {
	var startCalls, execCalls, streamCalls, revokeCalls, lifecycleCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != "workspace-key" {
			t.Fatal("wrong workspace API key")
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/machines/m_test/desktop":
			startCalls.Add(1)
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body["action"] != "start" || body["width"] != float64(1600) || body["height"] != float64(900) {
				t.Fatalf("unexpected dimensions: %#v", body)
			}
			// The idempotent start endpoint reports the pre-existing default
			// geometry; the following exec request must resize the live Xvnc.
			_, _ = w.Write([]byte(`{"installed":true,"running":true,"width":1280,"height":800}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v1/machines/m_test/exec":
			execCalls.Add(1)
			var body struct {
				Cmd            string `json:"cmd"`
				TimeoutSeconds int    `json:"timeoutSeconds"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(body.Cmd, `xrandr --output "$output" --mode "$requested" --pos 0x0`) || !strings.Contains(body.Cmd, "DISPLAY=:1") || body.TimeoutSeconds != 20 {
				t.Fatalf("unexpected live display resize command: %+v", body)
			}
			_, _ = w.Write([]byte(`{"stdout":"Screen 0: minimum 32 x 32, current 1600 x 900, maximum 32768 x 32768\nVNC-0 connected 1600x900+0+0 (normal left inverted right x axis y axis)\n__INSTA_XRANDR_OUTPUT__=VNC-0\n__INSTA_XRANDR_CURRENT__=1600x900\n","stderr":"","exitCode":0,"timedOut":false,"truncated":false}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v1/machines/m_test/desktop/stream":
			streamCalls.Add(1)
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body["viewOnly"] != false || body["ttlSeconds"] != float64(DesktopStreamTTLSeconds) {
				t.Fatalf("unexpected stream body: %#v", body)
			}
			_, _ = fmt.Fprintf(w, `{"url":"https://instabox.sh/desktop/test","expiresAt":%q}`, time.Now().UTC().Add(24*time.Hour).Format(time.RFC3339))
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/machines/m_test/desktop/stream":
			revokeCalls.Add(1)
			w.WriteHeader(http.StatusNoContent)
		case strings.Contains(r.URL.Path, "/start") || strings.Contains(r.URL.Path, "/resume") || strings.Contains(r.URL.Path, "/suspend") || strings.Contains(r.URL.Path, "/pause"):
			lifecycleCalls.Add(1)
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()
	api := NewAPI()
	api.base = srv.URL + "/v1"
	now := time.Now().UTC()
	store := &memStore{s: State{Poll: 15, Accounts: []Account{{ID: "account", Name: "Production", Enabled: true, Next: now.Add(time.Hour)}}, Machines: []Machine{{ID: "account/m_test", ProviderID: "m_test", Account: "account", Name: "production-vps", State: "RUNNING", Seen: now}}}}
	e, err := NewWithAPI(store, api)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	e.mu.Lock()
	e.keys["account"] = "workspace-key"
	if i := machineIndex(&e.st, "account/m_test"); i >= 0 {
		e.st.Machines[i].Uncertain = false
		e.st.Machines[i].Seen = now
	}
	e.mu.Unlock()

	session, err := e.StartRemoteDesktop("account/m_test", 1600, 900)
	if err != nil {
		t.Fatal(err)
	}
	if session.Stream.URL == "" || !session.Status.Reported || session.Status.Width != 1600 || session.Status.Height != 900 {
		t.Fatalf("unexpected desktop session: %+v", session)
	}
	if _, err := e.RefreshRemoteDesktopStream("account/m_test"); err != nil {
		t.Fatal(err)
	}
	if err := e.RevokeRemoteDesktopStreams("account/m_test"); err != nil {
		t.Fatal(err)
	}
	state, _ := e.Snapshot()
	m, _ := Find(state, "account/m_test")
	if m.State != "RUNNING" {
		t.Fatalf("desktop access changed VPS state to %s", m.State)
	}
	if startCalls.Load() != 1 || execCalls.Load() != 1 || streamCalls.Load() != 2 || revokeCalls.Load() != 1 || lifecycleCalls.Load() != 0 {
		t.Fatalf("unexpected API calls start=%d exec=%d stream=%d revoke=%d lifecycle=%d", startCalls.Load(), execCalls.Load(), streamCalls.Load(), revokeCalls.Load(), lifecycleCalls.Load())
	}
}

func TestRemoteDesktopDoesNotWakePausedVPS(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1) }))
	defer srv.Close()
	api := NewAPI()
	api.base = srv.URL + "/v1"
	now := time.Now().UTC()
	store := &memStore{s: State{Poll: 15, Accounts: []Account{{ID: "account", Name: "Production", Enabled: true, Next: now.Add(time.Hour)}}, Machines: []Machine{{ID: "account/m_test", ProviderID: "m_test", Account: "account", Name: "production-vps", State: "PAUSED", Seen: now}}}}
	e, err := NewWithAPI(store, api)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	e.mu.Lock()
	e.keys["account"] = "workspace-key"
	if i := machineIndex(&e.st, "account/m_test"); i >= 0 {
		e.st.Machines[i].Uncertain = false
		e.st.Machines[i].Seen = now
	}
	e.mu.Unlock()
	if _, err := e.StartRemoteDesktop("account/m_test", 1280, 800); err == nil {
		t.Fatal("paused VPS was allowed to start remote desktop")
	}
	if requests.Load() != 0 {
		t.Fatalf("paused VPS triggered %d provider calls", requests.Load())
	}
}

func TestDesktopDimensionsPersistOnMachineAndValidateProviderBounds(t *testing.T) {
	store := &memStore{s: State{Poll: 15, Accounts: []Account{{ID: "account", Name: "Production", Enabled: true}}, Machines: []Machine{{ID: "account/m_test", ProviderID: "m_test", Account: "account", Name: "production-vps", State: "RUNNING"}}}}
	e, err := NewWithAPI(store, NewAPI())
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if err := e.SetDesktopDimensions("account/m_test", 1920, 1080); err != nil {
		t.Fatal(err)
	}
	if err := e.SetDesktopDimensions("account/m_test", 799, 1080); err == nil {
		t.Fatal("invalid width accepted")
	}
	state, _ := e.Snapshot()
	m, _ := Find(state, "account/m_test")
	if m.DesktopWidth != 1920 || m.DesktopHeight != 1080 {
		t.Fatalf("desktop dimensions not persisted: %dx%d", m.DesktopWidth, m.DesktopHeight)
	}
	if store.s.Machines[0].DesktopWidth != 1920 || store.s.Machines[0].DesktopHeight != 1080 {
		t.Fatal("dimensions not saved to backing store")
	}
}

func TestSyncPrunesMachinesThatAreGoneOrOrphaned(t *testing.T) {
	now := time.Now().UTC()
	s := State{
		Accounts: []Account{{ID: "a1", Name: "one", Enabled: true}},
		Machines: []Machine{
			{ID: "a1/m1", ProviderID: "m1", Account: "a1", Name: "alive"},
			{ID: "a1/m2", ProviderID: "m2", Account: "a1", Name: "deleted"},
			{ID: "a1/m3", ProviderID: "m3", Account: "a1", Name: "busy"},
			{ID: "gone/m9", ProviderID: "m9", Account: "gone", Name: "orphan"},
			{ID: "demo-1", Account: "a1", Name: "demo", Demo: true},
		},
		Tasks:      []Task{{ID: "t1", Machine: "a1/m2"}, {ID: "t2", Machine: "a1/m1"}},
		Operations: []Operation{{ID: "op", MachineID: "a1/m3", AccountID: "a1", State: "RECONCILIATION_REQUIRED"}},
	}
	applyInventory(&s, "a1", []RemoteMachine{{ID: "m1", Name: "alive", State: "running"}}, now)
	names := map[string]bool{}
	for _, m := range s.Machines {
		names[m.Name] = true
	}
	if !names["alive"] || !names["demo"] || !names["busy"] {
		t.Fatalf("alive, demo and busy machines must be kept: %v", names)
	}
	if names["deleted"] || names["orphan"] {
		t.Fatalf("deleted and orphaned machines must be removed: %v", names)
	}
	if m, _ := Find(s, "a1/m3"); !m.Uncertain {
		t.Fatalf("machine with an unfinished operation should be kept as uncertain: %+v", m)
	}
	if len(s.Tasks) != 1 || s.Tasks[0].ID != "t2" {
		t.Fatalf("schedules for removed machines must be removed: %+v", s.Tasks)
	}
}

func TestClearEventsEmptiesActivityLog(t *testing.T) {
	e, err := New(&memStore{})
	if err != nil {
		t.Fatal(err)
	}
	e.mu.Lock()
	addEvent(&e.st, "box", "Inventory sync", "SUCCESS", time.Now().UTC())
	e.mu.Unlock()
	if err := e.ClearEvents(); err != nil {
		t.Fatal(err)
	}
	if s, _ := e.Snapshot(); len(s.Events) != 0 {
		t.Fatalf("events not cleared: %d", len(s.Events))
	}
}

func TestParseLocation(t *testing.T) {
	got, err := parseLocation(`{"success":true,"city":"Ashburn","region":"Virginia","country_code":"US"}`)
	if err != nil || got != "Ashburn, US" {
		t.Fatalf("got %q %v", got, err)
	}
	if got, _ = parseLocation(`{"success":true,"city":"","region":"Bavaria","country_code":"DE"}`); got != "Bavaria, DE" {
		t.Fatalf("region fallback: %q", got)
	}
	if _, err = parseLocation(`{"success":false,"message":"rate limited"}`); err == nil {
		t.Fatal("failure must be an error")
	}
	if _, err = parseLocation(`<html>`); err == nil {
		t.Fatal("garbage must be an error")
	}
}

func TestPrepareSSHAliasOfflineNeedsNoProviderRequest(t *testing.T) {
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("ssh-keygen not available")
	}
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected provider request %s %s", r.Method, r.URL.Path)
		http.NotFound(w, r)
	}))
	defer srv.Close()
	e, err := New(&memStore{})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	e.noAutoAlias = true
	e.api.base = srv.URL + "/v1"
	sshDir := filepath.Join(home, ".ssh")
	if err = os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatal(err)
	}
	known := filepath.Join(sshDir, "known_hosts")
	if err = sshconfig.UpsertHostCA(known, "donor", []string{"ssh.instabox.sh"}, "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIDNJ3test"); err != nil {
		t.Fatal(err)
	}
	e.mu.Lock()
	e.st.Accounts = append(e.st.Accounts, Account{ID: "acct-x", Name: "x", Enabled: true})
	e.st.Machines = append(e.st.Machines,
		Machine{ID: "acct-x/m_donor", ProviderID: "m_donor", Account: "acct-x", Name: "donor", State: "RUNNING", SSHAlias: "donor", SSHHost: "ssh.instabox.sh", SSHPort: 2222, SSHKnownHostsPath: known},
		Machine{ID: "acct-x/m_new", ProviderID: "m_new", Account: "acct-x", Name: "paused-box", State: "PAUSED"})
	e.mu.Unlock()
	if err = e.PrepareSSHAliasOffline("acct-x/m_new", "paused-box"); err != nil {
		t.Fatal(err)
	}
	cfg, _ := os.ReadFile(filepath.Join(sshDir, "config"))
	for _, want := range []string{"Host paused-box", "HostName ssh.instabox.sh", "Port 2222", "User m_new"} {
		if !strings.Contains(string(cfg), want) {
			t.Fatalf("config missing %q:\n%s", want, cfg)
		}
	}
	kh, _ := os.ReadFile(known)
	if !strings.Contains(string(kh), "HOST CA paused-box") {
		t.Fatal("host trust not written for the new alias")
	}
	s, _ := e.Snapshot()
	m, _ := Find(s, "acct-x/m_new")
	if m.SSHAlias != "paused-box" || m.SSHUsername != "m_new" || m.SSHPrivateKeyPath == "" || !m.SSHCertificateExpiresAt.IsZero() {
		t.Fatalf("machine state %+v", m)
	}
}

func init() {
	lookupLocation = func(string) (string, error) { return "", errors.New("location lookup is disabled in tests") }
}

// The whole story: add a workspace, its running machine gets an alias and a
// certificate with no clicks, and when that certificate expires it is renewed
// and the alias updated automatically.
func TestAddedAccountGetsAliasAndExpiredCertRenewsAutomatically(t *testing.T) {
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("ssh-keygen not available")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	var issued atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/me":
			_, _ = w.Write([]byte(`{"orgId":"org_flow"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/v1/machines":
			_, _ = w.Write([]byte(`{"machines":[{"id":"m_flow","name":"flow-box","state":"running"}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/v1/machines/m_flow":
			_, _ = w.Write([]byte(`{"id":"m_flow","name":"flow-box","state":"running"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v1/machines/m_flow/connections":
			n := issued.Add(1)
			w.WriteHeader(http.StatusCreated)
			_, _ = fmt.Fprintf(w, `{"id":"cn_%d","machineId":"m_flow","transport":"ssh","host":"ssh.instabox.sh","port":2222,"username":"m_flow","certificate":"ssh-ed25519-cert-v01@openssh.com CERT%d","expiresAt":%q,"hostTrust":{"type":"ca","publicKey":"ssh-ed25519 AAAACA","principals":["ssh.instabox.sh"]}}`, n, n, time.Now().UTC().Add(24*time.Hour).Format(time.RFC3339))
		default:
			t.Logf("unhandled %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	e, err := New(&memStore{})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	e.api.base = srv.URL + "/v1"
	if err = e.Connect("Flow workspace", "flow-key"); err != nil {
		t.Fatal(err)
	}
	waitFor := func(what string, ok func(Machine) bool) Machine {
		t.Helper()
		deadline := time.Now().Add(15 * time.Second)
		for time.Now().Before(deadline) {
			e.Tick(time.Now())
			s, _ := e.Snapshot()
			for _, m := range s.Machines {
				if !m.Demo && ok(m) {
					return m
				}
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s (certificate requests=%d)", what, issued.Load())
		return Machine{}
	}
	m := waitFor("alias and certificate", func(m Machine) bool {
		return m.SSHAlias == "flow-box" && m.SSHCertificateExpiresAt.After(time.Now().Add(23*time.Hour))
	})
	cfg, _ := os.ReadFile(filepath.Join(home, ".ssh", "config"))
	if !strings.Contains(string(cfg), "Host flow-box") {
		t.Fatalf("alias missing from SSH config:\n%s", cfg)
	}
	if b, _ := os.ReadFile(m.SSHCertificatePath); !strings.Contains(string(b), "CERT1") {
		t.Fatalf("first certificate not written: %q", b)
	}

	// The certificate expires.
	e.mu.Lock()
	if i := machineIndex(&e.st, m.ID); i >= 0 {
		e.st.Machines[i].SSHCertificateExpiresAt = time.Now().UTC().Add(-time.Minute)
	}
	e.mu.Unlock()
	m = waitFor("automatic renewal", func(m Machine) bool {
		return m.SSHAlias == "flow-box" && m.SSHCertificateExpiresAt.After(time.Now().Add(23*time.Hour))
	})
	if b, _ := os.ReadFile(m.SSHCertificatePath); !strings.Contains(string(b), "CERT2") {
		t.Fatalf("renewed certificate not written: %q", b)
	}
	if issued.Load() != 2 {
		t.Fatalf("certificate requests=%d, want exactly 2 (issue + renew)", issued.Load())
	}
}

// A paused machine gets its alias without any provider request; the
// certificate follows by itself as soon as the machine is seen running.
func TestPausedMachineAliasThenCertificateOnResume(t *testing.T) {
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("ssh-keygen not available")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatal(err)
	}
	known := filepath.Join(sshDir, "known_hosts")
	if err := sshconfig.UpsertHostCA(known, "donor", []string{"ssh.instabox.sh"}, "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIDNJ3test"); err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/v1/machines/m_new/connections" {
			requests.Add(1)
			w.WriteHeader(http.StatusCreated)
			_, _ = fmt.Fprintf(w, `{"id":"cn","machineId":"m_new","transport":"ssh","host":"ssh.instabox.sh","port":2222,"username":"m_new","certificate":"ssh-ed25519-cert-v01@openssh.com NEWCERT","expiresAt":%q,"hostTrust":{"type":"ca","publicKey":"ssh-ed25519 AAAACA","principals":["ssh.instabox.sh"]}}`, time.Now().UTC().Add(24*time.Hour).Format(time.RFC3339))
			return
		}
		t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		http.NotFound(w, r)
	}))
	defer srv.Close()
	now := time.Now().UTC()
	far := now.Add(24 * time.Hour)
	store := &memStore{s: State{Poll: 15,
		Accounts: []Account{{ID: "acct-x", Name: "x", Enabled: true, Next: far}},
		Machines: []Machine{
			{ID: "acct-x/m_donor", ProviderID: "m_donor", Account: "acct-x", Name: "donor", State: "RUNNING", Seen: now, SSHAlias: "donor", SSHHost: "ssh.instabox.sh", SSHPort: 2222, SSHKnownHostsPath: known, SSHCertificateExpiresAt: far},
			{ID: "acct-x/m_new", ProviderID: "m_new", Account: "acct-x", Name: "new-box", State: "PAUSED", Seen: now},
		}}}
	e, err := NewWithAPI(store, &API{base: srv.URL + "/v1", client: http.DefaultClient, longClient: http.DefaultClient, rateLimits: map[string]time.Time{}})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	e.mu.Lock()
	e.keys["acct-x"] = "key"
	for i := range e.st.Machines {
		e.st.Machines[i].Uncertain = false // startup marks machines uncertain until the key is loaded
		e.st.Machines[i].Seen = now
	}
	e.mu.Unlock()
	wait := func(what string, ok func(Machine) bool) Machine {
		t.Helper()
		deadline := time.Now().Add(15 * time.Second)
		for time.Now().Before(deadline) {
			e.Tick(time.Now())
			s, _ := e.Snapshot()
			if m, found := Find(s, "acct-x/m_new"); found && ok(m) {
				return m
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s", what)
		return Machine{}
	}
	wait("offline alias", func(m Machine) bool { return m.SSHAlias == "new-box" })
	if requests.Load() != 0 {
		t.Fatal("the paused machine's alias must not contact the provider")
	}
	// The machine is resumed (by the user) and seen running.
	e.mu.Lock()
	if i := machineIndex(&e.st, "acct-x/m_new"); i >= 0 {
		e.st.Machines[i].State = "RUNNING"
	}
	e.mu.Unlock()
	m := wait("certificate after resume", func(m Machine) bool { return m.SSHCertificateExpiresAt.After(time.Now().Add(23 * time.Hour)) })
	if b, _ := os.ReadFile(m.SSHCertificatePath); !strings.Contains(string(b), "NEWCERT") {
		t.Fatalf("certificate file: %q", b)
	}
}

func TestAlwaysOnResumesOnlyAfterCooldownAndCapsAttempts(t *testing.T) {
	now := time.Now().UTC()
	store := &memStore{s: State{
		Poll:     15,
		Accounts: []Account{{ID: "a", Name: "Prod", Enabled: true}},
		Machines: []Machine{
			{ID: "a/cool", Account: "a", Name: "cooling", State: "PAUSED", AlwaysOn: true, CooldownUntil: now.Add(time.Hour), LastPausedAt: now.Add(-time.Hour)},
			{ID: "a/fresh", Account: "a", Name: "fresh", State: "PAUSED", AlwaysOn: true, LastPausedAt: now.Add(-time.Minute)},
			{ID: "a/ok", Account: "a", Name: "ok", State: "PAUSED", AlwaysOn: true, LastPausedAt: now.Add(-time.Hour)},
			{ID: "a/off", Account: "a", Name: "off", State: "PAUSED", LastPausedAt: now.Add(-time.Hour)},
			{ID: "a/capped", Account: "a", Name: "capped", State: "PAUSED", AlwaysOn: true, AlwaysOnAttempts: AlwaysOnMaxAttempts, LastPausedAt: now.Add(-time.Hour)},
		},
	}}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	e.mu.Lock()
	e.liveWritesEnabled = true
	e.keys["a"] = "key"
	for i := range e.st.Machines {
		e.st.Machines[i].Uncertain = false
	}
	due := e.alwaysOnDueLocked(now)
	again := e.alwaysOnDueLocked(now.Add(30 * time.Second))
	e.mu.Unlock()
	if len(due) != 1 || due[0] != "a/ok" {
		t.Fatalf("only the cooled-down settled machine may be resumed, got %v", due)
	}
	if len(again) != 0 {
		t.Fatalf("attempts must be spaced by AlwaysOnMinGap, got %v", again)
	}
	s, _ := e.Snapshot()
	if m, _ := Find(s, "a/capped"); m.AlwaysOn {
		t.Fatal("always-on must disable itself after the attempt cap")
	}
}

func TestAlwaysOnDryRunNeverSendsAndLogsOncePerPause(t *testing.T) {
	now := time.Now().UTC()
	store := &memStore{s: State{
		Poll:     15,
		Accounts: []Account{{ID: "a", Name: "Prod", Enabled: true}},
		Machines: []Machine{{ID: "a/m", Account: "a", Name: "m", State: "PAUSED", AlwaysOn: true, AlwaysOnDryRun: true, LastPausedAt: now.Add(-time.Hour)}},
	}}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	e.mu.Lock()
	e.keys["a"] = "key"
	e.st.Machines[0].Uncertain = false
	d1 := e.alwaysOnDueLocked(now)
	d2 := e.alwaysOnDueLocked(now.Add(10 * time.Minute))
	e.mu.Unlock()
	if len(d1) != 0 || len(d2) != 0 {
		t.Fatalf("dry run must never return a machine to resume: %v %v", d1, d2)
	}
	s, _ := e.Snapshot()
	n := 0
	for _, ev := range s.Events {
		if strings.Contains(ev.Result, "DRY RUN · PROVIDER COOLDOWN CLEAR") {
			n++
		}
	}
	m, _ := Find(s, "a/m")
	if n != 1 || m.AlwaysOnAttempts != 0 {
		t.Fatalf("expected one dry-run event and no attempts counted, got %d events, %d attempts", n, m.AlwaysOnAttempts)
	}
}
