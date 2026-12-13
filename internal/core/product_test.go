package core

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestGroupsTagsFavoritesAndSavedViews(t *testing.T) {
	now := time.Now().UTC()
	store := &memStore{s: State{Poll: 15, Accounts: []Account{{ID: "acct-a", Name: "Production", Enabled: true, Health: "Connected", LastSync: now}}, Machines: []Machine{
		{ID: "acct-a/m1", ProviderID: "m1", Account: "acct-a", Name: "api-prod", State: "RUNNING", Seen: now, SSHAlias: "api-prod"},
		{ID: "acct-a/m2", ProviderID: "m2", Account: "acct-a", Name: "worker-dev", State: "PAUSED", Seen: now},
	}}}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	gid, err := e.CreateGroup("Production", "indigo")
	if err != nil {
		t.Fatal(err)
	}
	if err = e.SetMachineOrganization("acct-a/m1", gid, []string{"critical", "api", "Critical"}, true); err != nil {
		t.Fatal(err)
	}
	viewID, err := e.SaveView(SavedView{Name: "Critical production", AccountID: "acct-a", GroupID: gid, FavoritesOnly: true, Tag: "critical", StateFilter: "RUNNING"})
	if err != nil {
		t.Fatal(err)
	}
	s, _ := e.Snapshot()
	if len(s.Groups) != 1 || len(s.SavedViews) != 1 || s.Machines[0].GroupID != gid || !s.Machines[0].Favorite || len(s.Machines[0].Tags) != 2 {
		t.Fatalf("organization not persisted: %+v", s)
	}
	view := s.SavedViews[0]
	got := FilterSavedView(s, view, now)
	if len(got) != 1 || got[0].ID != "acct-a/m1" {
		t.Fatalf("saved view returned wrong machines: %+v", got)
	}
	if err := e.DeleteSavedView(viewID); err != nil {
		t.Fatal(err)
	}
	if err := e.DeleteGroup(gid); err != nil {
		t.Fatal(err)
	}
	s, _ = e.Snapshot()
	if s.Machines[0].GroupID != "" || len(s.Machines) != 2 {
		t.Fatalf("group delete damaged VPS data: %+v", s.Machines)
	}
}

func TestGlobalAutomationPauseAndSessionWriteGate(t *testing.T) {
	var posts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posts.Add(1)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/machines":
			w.Write([]byte(`{"machines":[]}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	api := NewAPI()
	api.base = srv.URL + "/v1"
	now := time.Now().UTC()
	store := &memStore{s: State{Poll: 15, Accounts: []Account{{ID: "acct-a", Name: "A", Enabled: true, Health: "Connected", LastSync: now}}, Machines: []Machine{{ID: "acct-a/m1", ProviderID: "m1", Account: "acct-a", Name: "m1", State: "RUNNING", Seen: now}}, Tasks: []Task{{ID: "task-1", Machine: "acct-a/m1", Action: "Pause", At: now.Add(-5 * time.Second), Enabled: true}}}}
	e, err := NewWithAPI(store, api)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	e.mu.Lock()
	e.keys["acct-a"] = "test-key"
	e.st.Tasks[0].At = now.Add(-5 * time.Second)
	e.mu.Unlock()
	if err := e.QueueAction("acct-a/m1", "Pause"); err == nil || !strings.Contains(err.Error(), "live lifecycle writes are disabled") {
		t.Fatalf("session write gate missing: %v", err)
	}
	e.Tick(now.Add(time.Second))
	s, _ := e.Snapshot()
	if posts.Load() != 0 {
		t.Fatalf("unexpected lifecycle POST count %d", posts.Load())
	}
	if len(s.Tasks) != 1 || s.Tasks[0].Enabled {
		t.Fatalf("due task should be skipped and completed while live writes are disabled: %+v", s.Tasks)
	}
	if len(s.Events) == 0 || !strings.Contains(s.Events[0].Result, "LIVE WRITES WERE NOT ENABLED") {
		t.Fatalf("missing safe-skip audit: %+v", s.Events)
	}
}

func TestGlobalAutomationPauseDefersDueTasks(t *testing.T) {
	now := time.Now().UTC()
	store := &memStore{s: State{Poll: 15, AutomationPaused: true, Accounts: []Account{{ID: "a", Name: "A", Enabled: true, Health: "Connected", LastSync: now}}, Machines: []Machine{{ID: "a/m", ProviderID: "m", Account: "a", Name: "m", State: "RUNNING", Seen: now}}, Tasks: []Task{{ID: "t", Machine: "a/m", Action: "Pause", At: now.Add(-time.Minute), Enabled: true}}}}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	e.Tick(now)
	s, _ := e.Snapshot()
	if len(s.Tasks) != 1 || !s.Tasks[0].Enabled {
		t.Fatalf("globally paused task should remain pending: %+v", s.Tasks)
	}
}

func TestFleetHealthSummary(t *testing.T) {
	now := time.Now().UTC()
	s := State{Accounts: []Account{{ID: "a", Enabled: true, Health: "Connected", LastSync: now}, {ID: "b", Enabled: false, Health: "Disabled"}}, Machines: []Machine{
		{ID: "a/m1", Account: "a", State: "RUNNING", Seen: now, SSHAlias: "one", SSHHost: "ssh.example", SSHCertificatePath: "cert"},
		{ID: "a/m2", Account: "a", State: "PAUSED", Seen: now.Add(-time.Hour), Uncertain: true, CooldownUntil: now.Add(time.Hour)},
	}, Operations: []Operation{{ID: "op", MachineID: "a/m2", State: "WAITING_FOR_PROVIDER"}}}
	h := SummarizeFleet(s, now)
	if h.Accounts != 2 || h.ConnectedAccounts != 1 || h.DisabledAccounts != 1 || h.Machines != 2 || h.Running != 1 || h.Paused != 1 || h.Stale != 1 || h.Cooldown != 1 || h.PendingOperations != 1 || h.SSHReady != 1 || h.SSHNeedsSetup != 1 {
		t.Fatalf("unexpected fleet summary: %+v", h)
	}
}

func TestNotificationQuietHours(t *testing.T) {
	r := DefaultNotificationRules()
	r.QuietHoursEnabled = true
	r.QuietStart = "22:00"
	r.QuietEnd = "07:00"
	r.TimeZone = "UTC"
	if NotificationEnabled(r, "cooldown_start", time.Date(2026, 1, 1, 23, 0, 0, 0, time.UTC)) {
		t.Fatal("notification should be muted during quiet hours")
	}
	if !NotificationEnabled(r, "cooldown_start", time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)) {
		t.Fatal("notification should be enabled outside quiet hours")
	}
}

func TestUpdateManifestURLRequiresHTTPSAndPersists(t *testing.T) {
	e, err := New(&memStore{s: State{Poll: 15}})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if err := e.SetUpdateManifestURL("http://updates.example.test/manifest.json"); err == nil {
		t.Fatal("HTTP update source accepted")
	}
	if err := e.SetUpdateManifestURL("https://updates.example.test/manifest.json"); err != nil {
		t.Fatal(err)
	}
	s, _ := e.Snapshot()
	if s.UpdateManifestURL != "https://updates.example.test/manifest.json" {
		t.Fatalf("update source not persisted: %q", s.UpdateManifestURL)
	}
}

func TestSchedulePreviewRequiresLiveAuthorizationAndFreshProviderState(t *testing.T) {
	now := time.Now().UTC()
	store := &memStore{s: State{Poll: 15, Accounts: []Account{{ID: "a", Name: "Production", Enabled: true, Health: "Connected", LastSync: now}}, Machines: []Machine{{ID: "a/m", ProviderID: "m", Account: "a", Name: "api", State: "RUNNING", Seen: now}}}}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	e.mu.Lock()
	e.keys["a"] = "test-key"
	e.mu.Unlock()
	preview, err := e.PreviewOneTimeSchedule("a/m", "Pause", now.Add(time.Minute), now)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Eligible || len(preview.Reasons) == 0 || !strings.Contains(strings.Join(preview.Reasons, " "), "Live writes") {
		t.Fatalf("preview should block without session authorization: %+v", preview)
	}
	e.mu.Lock()
	e.st.Machines[0].Uncertain = false
	e.st.Machines[0].Seen = now
	e.mu.Unlock()
	e.SetLiveWritesEnabled(true)
	preview, err = e.PreviewOneTimeSchedule("a/m", "Pause", now.Add(time.Minute), now)
	if err != nil {
		t.Fatal(err)
	}
	if !preview.Eligible {
		t.Fatalf("fresh running VPS should be eligible after explicit authorization: %+v", preview)
	}
}

func TestNotificationRulesRejectInvalidTimezoneAndQuietHours(t *testing.T) {
	e, err := New(&memStore{s: State{Poll: 15}})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	r := DefaultNotificationRules()
	r.QuietHoursEnabled = true
	r.QuietStart = "25:99"
	if err := e.SetNotificationRules(r); err == nil {
		t.Fatal("invalid quiet-hours time accepted")
	}
	r.QuietStart = "22:00"
	r.QuietEnd = "07:00"
	r.TimeZone = "No/Such_Zone"
	if err := e.SetNotificationRules(r); err == nil {
		t.Fatal("invalid IANA time zone accepted")
	}
}

func TestCooldownWarningIsQueuedOnceAndPersisted(t *testing.T) {
	now := time.Now().UTC()
	state := State{Poll: 15, Notifications: DefaultNotificationRules(), Accounts: []Account{{ID: "a", Name: "A", Enabled: true, Health: "Connected", LastSync: now}}, Machines: []Machine{{ID: "a/m", ProviderID: "m", Account: "a", Name: "m", State: "PAUSED", Seen: now, CooldownUntil: now.Add(5 * time.Minute)}}}
	e, err := New(&memStore{s: state})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	e.Tick(now)
	warnings := e.PendingCooldownWarnings()
	if len(warnings) != 1 || warnings[0].ID != "a/m" {
		t.Fatalf("expected one cooldown warning: %+v", warnings)
	}
	if err := e.MarkCooldownWarningDelivered("a/m"); err != nil {
		t.Fatal(err)
	}
	e.Tick(now.Add(time.Minute))
	if got := e.PendingCooldownWarnings(); len(got) != 0 {
		t.Fatalf("cooldown warning was queued more than once: %+v", got)
	}
}
