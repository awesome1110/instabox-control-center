package core

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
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
	if !errors.As(e, &ae) || Backoff(e) != 180*time.Second {
		t.Fatal(e)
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
	if err = e.Schedule(live.ID, "Pause", at); err != nil {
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
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["publicKey"] != "ssh-ed25519 AAAATEST account" {
			t.Errorf("wrong public key body: %#v", body)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"cn_1","machineId":"m_test","transport":"ssh","host":"api.instabox.sh","port":2222,"username":"m_test","certificate":"ssh-ed25519-cert-v01@openssh.com AAAACERT","expiresAt":"2026-12-13T10:00:00Z","hostTrust":{"type":"ca","publicKey":"ssh-ed25519 AAAACA","principals":["api.instabox.sh"]}}`))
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
