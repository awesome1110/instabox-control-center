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

func TestOperationalSavedViewFiltersShareStaleAndReadinessSemantics(t *testing.T) {
	now := time.Now().UTC()
	s := State{
		Accounts: []Account{{ID: "acct", Name: "Production", Enabled: true, Health: "Connected", LastSync: now}},
		Machines: []Machine{
			{ID: "acct/favorite", Account: "acct", Name: "favorite", State: "RUNNING", Seen: now, Favorite: true},
			{ID: "acct/cooldown", Account: "acct", Name: "cooldown", State: "PAUSED", Seen: now, CooldownUntil: now.Add(time.Hour)},
			{ID: "acct/stale", Account: "acct", Name: "stale", State: "RUNNING", Seen: now.Add(-time.Minute)},
			{ID: "acct/pending", Account: "acct", Name: "pending", State: "RUNNING", Seen: now},
			{ID: "acct/ssh", Account: "acct", Name: "ssh", State: "RUNNING", Seen: now, SSHAlias: "ssh", SSHHost: "gateway.example", SSHCertificatePath: "cert.pub"},
			{ID: "acct/demo", Account: "acct", Name: "demo", State: "RUNNING", Seen: now, Demo: true, Favorite: true},
		},
		Operations: []Operation{{ID: "op", MachineID: "acct/pending", State: "WAITING_FOR_PROVIDER"}},
	}
	cases := []struct {
		name string
		view SavedView
		want string
	}{
		{"favorites", SavedView{FavoritesOnly: true}, "acct/favorite"},
		{"cooldown", SavedView{CooldownOnly: true}, "acct/cooldown"},
		{"stale by observation age", SavedView{StaleOnly: true}, "acct/stale"},
		{"pending operation", SavedView{PendingOnly: true}, "acct/pending"},
		{"ssh ready", SavedView{SSHReadyOnly: true}, "acct/ssh"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := FilterSavedView(s, tc.view, now)
			if len(got) != 1 || got[0].ID != tc.want {
				t.Fatalf("FilterSavedView(%s) = %+v, want %s", tc.name, got, tc.want)
			}
		})
	}
	if !IsMachineStale(s.Machines[2], now) {
		t.Fatal("machine with an observation older than 45 seconds should be stale")
	}
	if IsMachineStale(s.Machines[0], now) {
		t.Fatal("fresh, certain machine should not be stale")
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

func TestFleetHealthCertificateWarningUsesTwoHourWindow(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	s := State{Machines: []Machine{
		{ID: "soon", SSHCertificateExpiresAt: now.Add(90 * time.Minute)},
		{ID: "later", SSHCertificateExpiresAt: now.Add(12 * time.Hour)},
		{ID: "expired", SSHCertificateExpiresAt: now.Add(-time.Minute)},
	}}
	h := SummarizeFleet(s, now)
	if h.ExpiringCertificates != 1 {
		t.Fatalf("expected only the certificate within the two-hour warning window, got %d", h.ExpiringCertificates)
	}
}

func TestBuiltInAutomationTemplatesAreReusableAndIndependent(t *testing.T) {
	templates := BuiltInScheduleTemplates()
	if len(templates) != 4 {
		t.Fatalf("got %d templates, want 4", len(templates))
	}
	if templates[0].ID != "weekday-start" || templates[0].Action != "Resume" || templates[0].Recurrence != "WEEKLY" || FormatWeekdays(templates[0].Weekdays) != "MON,TUE,WED,THU,FRI" {
		t.Fatalf("unexpected weekday-start template: %+v", templates[0])
	}
	templates[0].Weekdays[0] = time.Sunday
	again := BuiltInScheduleTemplates()
	if again[0].Weekdays[0] != time.Monday {
		t.Fatal("mutating a returned template must not mutate the built-in template catalog")
	}
}

func TestAutomationScheduleConflictAndPerTaskPauseResume(t *testing.T) {
	now := time.Now().UTC()
	store := &memStore{s: State{
		Poll:     15,
		Accounts: []Account{{ID: "a", Name: "Production", Enabled: true, Health: "Connected", LastSync: now, Next: now.Add(time.Hour)}},
		Machines: []Machine{{ID: "a/m", ProviderID: "m", Account: "a", Name: "api", State: "RUNNING", Seen: now}},
	}}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	e.SetLiveWritesEnabled(true)
	e.mu.Lock()
	e.keys["a"] = "test-key"
	e.st.Machines[0].Uncertain = false
	e.st.Machines[0].Seen = now
	e.st.Accounts[0].Next = now.Add(time.Hour)
	e.mu.Unlock()

	days := []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday}
	if err := e.ScheduleRecurringNamed("a/m", "Pause", "WEEKLY", "UTC", "18:00", days, "Weekday stop", "weekday-stop"); err != nil {
		t.Fatal(err)
	}
	if err := e.ScheduleRecurringNamed("a/m", "Resume", "WEEKLY", "UTC", "18:00", days, "Conflicting start", "weekday-start"); err == nil || !strings.Contains(err.Error(), "conflicts") {
		t.Fatalf("opposing schedule at the same wall-clock occurrence should be rejected: %v", err)
	}
	if err := e.ScheduleRecurringNamed("a/m", "Pause", "DAILY", "UTC", "18:00", nil, "Daily conflict", "daily-stop"); err == nil || !strings.Contains(err.Error(), "conflicts") {
		t.Fatalf("daily schedule should conflict with a weekly schedule on overlapping days: %v", err)
	}

	s, _ := e.Snapshot()
	if len(s.Tasks) != 1 {
		t.Fatalf("expected one schedule after conflict rejection, got %d", len(s.Tasks))
	}
	taskID := s.Tasks[0].ID
	if err := e.SetTaskPaused(taskID, true); err != nil {
		t.Fatal(err)
	}
	if err := e.ScheduleRecurringNamed("a/m", "Resume", "WEEKLY", "UTC", "18:00", days, "Replacement start", "weekday-start"); err != nil {
		t.Fatalf("paused schedule should not reserve its occurrence: %v", err)
	}
	if err := e.SetTaskPaused(taskID, false); err == nil || !strings.Contains(err.Error(), "conflicts") {
		t.Fatalf("resuming a paused schedule must recheck conflicts: %v", err)
	}
	if err := e.Cancel("unused"); err == nil {
		t.Fatal("cancelling an unknown schedule should fail")
	}
	s, _ = e.Snapshot()
	var replacementID string
	for _, task := range s.Tasks {
		if task.Name == "Replacement start" {
			replacementID = task.ID
		}
	}
	if replacementID == "" {
		t.Fatal("replacement schedule not persisted")
	}
	if err := e.Cancel(replacementID); err != nil {
		t.Fatal(err)
	}
	e.mu.Lock()
	_ = e.change(func(st *State) error { st.Tasks[0].At = time.Now().UTC().Add(-time.Minute); return nil })
	e.mu.Unlock()
	e.Tick(time.Now().UTC())
	s, _ = e.Snapshot()
	if !s.Tasks[0].Paused || !s.Tasks[0].Enabled || len(s.Operations) != 0 {
		t.Fatalf("paused schedule should not dispatch when due: task=%+v operations=%+v", s.Tasks[0], s.Operations)
	}
	if err := e.SetTaskPaused(taskID, false); err != nil {
		t.Fatal(err)
	}
	s, _ = e.Snapshot()
	if s.Tasks[0].Paused || !s.Tasks[0].At.After(time.Now()) {
		t.Fatalf("resuming a recurring schedule must compute the next future occurrence: %+v", s.Tasks[0])
	}
	foundHistory := false
	for _, ev := range s.Events {
		if ev.TaskID == taskID && strings.Contains(ev.Result, "RESUMED BY USER") {
			foundHistory = true
			break
		}
	}
	if !foundHistory {
		t.Fatal("per-schedule resume should be recorded with its task identity")
	}
}

func TestExpiredOneTimeScheduleDoesNotReplayAfterPause(t *testing.T) {
	now := time.Now().UTC()
	store := &memStore{s: State{
		Poll:     15,
		Accounts: []Account{{ID: "a", Name: "A", Enabled: true, Health: "Connected", LastSync: now, Next: now.Add(time.Hour)}},
		Machines: []Machine{{ID: "a/m", ProviderID: "m", Account: "a", Name: "api", State: "RUNNING", Seen: now}},
		Tasks:    []Task{{ID: "once", Machine: "a/m", Action: "Pause", At: now.Add(-time.Minute), Enabled: true, Paused: true, Recurrence: "ONCE"}},
	}}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if err := e.SetTaskPaused("once", false); err != nil {
		t.Fatal(err)
	}
	s, _ := e.Snapshot()
	if s.Tasks[0].Enabled || s.Tasks[0].Paused || s.Tasks[0].MissedRuns != 1 || !strings.Contains(s.Tasks[0].LastResult, "MISSED") {
		t.Fatalf("expired one-time task should be closed as missed, not replayed: %+v", s.Tasks[0])
	}
	if len(s.Operations) != 0 {
		t.Fatalf("expired one-time task unexpectedly created operations: %+v", s.Operations)
	}
}

func TestInterruptedScheduleDispatchIsNotReplayedOnStartup(t *testing.T) {
	now := time.Now().UTC()
	store := &memStore{s: State{
		Poll:     15,
		Accounts: []Account{{ID: "a", Name: "A", Enabled: true, Health: "Connected", LastSync: now, Next: now.Add(time.Hour)}},
		Machines: []Machine{{ID: "a/m", ProviderID: "m", Account: "a", Name: "api", State: "RUNNING", Seen: now}},
		Tasks:    []Task{{ID: "once", Machine: "a/m", Action: "Pause", At: now.Add(time.Minute), Enabled: true, Dispatching: true, Recurrence: "ONCE"}},
	}}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	s, _ := e.Snapshot()
	if s.Tasks[0].Enabled || s.Tasks[0].Dispatching || s.Tasks[0].LastResult != "INTERRUPTED · NOT REPLAYED" {
		t.Fatalf("startup should close an interrupted one-time dispatch without replay: %+v", s.Tasks[0])
	}
	found := false
	for _, ev := range s.Events {
		if ev.TaskID == "once" && strings.Contains(ev.Result, "NOT REPLAYED") {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("startup recovery must record an automation audit event")
	}
}

func TestGlobalPauseBeforeScheduledDispatchPreventsSubmission(t *testing.T) {
	now := time.Now().UTC()
	store := &memStore{s: State{
		Poll:     15,
		Accounts: []Account{{ID: "a", Name: "A", Enabled: true, Health: "Connected", LastSync: now, Next: now.Add(time.Hour)}},
		Machines: []Machine{{ID: "a/m", ProviderID: "m", Account: "a", Name: "api", State: "RUNNING", Seen: now}},
		Tasks:    []Task{{ID: "scheduled", Machine: "a/m", Action: "Pause", At: now.Add(time.Minute), Enabled: true, Dispatching: true, Recurrence: "DAILY", TimeZone: "UTC", LocalTime: "00:00"}},
	}}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	e.SetLiveWritesEnabled(true)
	e.mu.Lock()
	e.keys["a"] = "test-key"
	e.st.Accounts[0].Next = now.Add(time.Hour)
	e.st.AutomationPaused = true
	e.mu.Unlock()
	if err := e.queueScheduledAction("scheduled", "a/m", "Pause"); err == nil || !strings.Contains(err.Error(), "global automation") {
		t.Fatalf("dispatch should be blocked by a global pause applied before submission: %v", err)
	}
	s, _ := e.Snapshot()
	if len(s.Operations) != 0 {
		t.Fatalf("global pause unexpectedly created a provider operation: %+v", s.Operations)
	}
	if s.Tasks[0].Dispatching {
		t.Fatal("failed dispatch should release the task's dispatch lock")
	}
}

func TestResumingPausedOneTimeScheduleRechecksConflict(t *testing.T) {
	now := time.Now().UTC()
	at := now.Add(10 * time.Minute)
	store := &memStore{s: State{
		Poll:     15,
		Accounts: []Account{{ID: "a", Name: "A", Enabled: true, Health: "Connected", LastSync: now, Next: now.Add(time.Hour)}},
		Machines: []Machine{{ID: "a/m", ProviderID: "m", Account: "a", Name: "api", State: "RUNNING", Seen: now}},
		Tasks:    []Task{{ID: "paused-once", Machine: "a/m", Action: "Pause", At: at, Enabled: true, Paused: true, Recurrence: "ONCE", TimeZone: "Local"}},
	}}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	e.mu.Lock()
	e.keys["a"] = "test-key"
	e.st.Accounts[0].Next = now.Add(time.Hour)
	e.mu.Unlock()
	if err := e.ScheduleNamed("a/m", "Resume", at, "Conflicting one-time"); err != nil {
		t.Fatalf("paused schedule should not reserve its time: %v", err)
	}
	if err := e.SetTaskPaused("paused-once", false); err == nil || !strings.Contains(err.Error(), "conflicts") {
		t.Fatalf("resuming a paused one-time schedule must recheck conflicts: %v", err)
	}
}

func TestIntelligenceSettingsDefaultsAndPersist(t *testing.T) {
	store := &memStore{s: State{Poll: 15}}
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	s, _ := e.Snapshot()
	if !s.Intelligence.ResourceAlertsEnabled || s.Intelligence.CPUWarningPct != 85 || s.Intelligence.MemoryWarningPct != 90 {
		t.Fatalf("unexpected migrated intelligence defaults: %+v", s.Intelligence)
	}
	settings := s.Intelligence
	settings.ResourceAlertsEnabled = false
	settings.CPUWarningPct = 80
	if err := e.SetIntelligenceSettings(settings); err != nil {
		t.Fatal(err)
	}
	s, _ = e.Snapshot()
	if s.Intelligence.ResourceAlertsEnabled || s.Intelligence.CPUWarningPct != 80 {
		t.Fatalf("intelligence settings were not persisted: %+v", s.Intelligence)
	}
	if err := e.SetIntelligenceSettings(coreBadIntelligenceSettings()); err == nil {
		t.Fatal("invalid threshold was accepted")
	}
}

func coreBadIntelligenceSettings() IntelligenceSettings {
	return IntelligenceSettings{ResourceAlertsEnabled: true, CPUWarningPct: 101, MemoryWarningPct: 90}
}

func TestResourceAlertNotificationsRespectQuietHours(t *testing.T) {
	r := DefaultNotificationRules()
	r.QuietHoursEnabled = true
	r.QuietStart = "22:00"
	r.QuietEnd = "07:00"
	r.TimeZone = "UTC"
	if NotificationEnabled(r, "resource_high", time.Date(2026, 12, 13, 23, 0, 0, 0, time.UTC)) {
		t.Fatal("resource alert notification should be muted during quiet hours")
	}
	if !NotificationEnabled(r, "resource_high", time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)) {
		t.Fatal("resource alert notification should be allowed outside quiet hours")
	}
}
