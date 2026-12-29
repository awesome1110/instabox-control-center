package core

import (
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
)

// SetLiveWritesEnabled changes the in-memory authorization for lifecycle writes.
// It is intentionally not persisted. The desktop GUI explicitly enables it on each launch.
func (e *Engine) SetLiveWritesEnabled(enabled bool) {
	e.mu.Lock()
	e.liveWritesEnabled = enabled
	e.mu.Unlock()
}

func (e *Engine) LiveWritesEnabled() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.liveWritesEnabled
}

func (e *Engine) SetAutomationPaused(paused bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.change(func(s *State) error {
		if s.AutomationPaused == paused {
			return nil
		}
		s.AutomationPaused = paused
		if paused {
			addEvent(s, "Automation", "Global automation", "PAUSED BY USER", time.Now().UTC())
		} else {
			addEvent(s, "Automation", "Global automation", "RESUMED BY USER · DUE TASKS WILL BE REVALIDATED", time.Now().UTC())
		}
		return nil
	})
}

func (e *Engine) CreateGroup(name, color string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 48 {
		return "", fmt.Errorf("group name must contain 1–48 characters")
	}
	if color == "" {
		color = "indigo"
	}
	if len(color) > 24 || strings.ContainsAny(color, "\r\n\x00") {
		return "", fmt.Errorf("invalid group color")
	}
	gid := id()
	e.mu.Lock()
	defer e.mu.Unlock()
	err := e.change(func(s *State) error {
		for _, g := range s.Groups {
			if strings.EqualFold(g.Name, name) {
				return fmt.Errorf("a group named %q already exists", name)
			}
		}
		now := time.Now().UTC()
		s.Groups = append(s.Groups, Group{ID: gid, Name: name, Color: color, CreatedAt: now, UpdatedAt: now})
		addEvent(s, name, "Create group", "CREATED", now)
		return nil
	})
	if err != nil {
		return "", err
	}
	return gid, nil
}

func (e *Engine) RenameGroup(groupID, name string) error {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 48 {
		return fmt.Errorf("group name must contain 1–48 characters")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.change(func(s *State) error {
		idx := -1
		for i := range s.Groups {
			if s.Groups[i].ID == groupID {
				idx = i
			} else if strings.EqualFold(s.Groups[i].Name, name) {
				return fmt.Errorf("a group named %q already exists", name)
			}
		}
		if idx < 0 {
			return fmt.Errorf("group not found")
		}
		s.Groups[idx].Name = name
		s.Groups[idx].UpdatedAt = time.Now().UTC()
		addEvent(s, name, "Rename group", "UPDATED", time.Now().UTC())
		return nil
	})
}

func (e *Engine) DeleteGroup(groupID string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.change(func(s *State) error {
		idx := -1
		name := ""
		for i := range s.Groups {
			if s.Groups[i].ID == groupID {
				idx, name = i, s.Groups[i].Name
				break
			}
		}
		if idx < 0 {
			return fmt.Errorf("group not found")
		}
		s.Groups = append(s.Groups[:idx], s.Groups[idx+1:]...)
		for i := range s.Machines {
			if s.Machines[i].GroupID == groupID {
				s.Machines[i].GroupID = ""
			}
		}
		for i := range s.SavedViews {
			if s.SavedViews[i].GroupID == groupID {
				s.SavedViews[i].GroupID = ""
			}
		}
		addEvent(s, name, "Delete group", "DELETED · VPS RECORDS AND HISTORY PRESERVED", time.Now().UTC())
		return nil
	})
}

func normalizeTags(tags []string) ([]string, error) {
	seen := map[string]bool{}
	out := make([]string, 0, len(tags))
	for _, raw := range tags {
		t := strings.TrimSpace(raw)
		if t == "" {
			continue
		}
		if len([]rune(t)) > 32 || strings.ContainsAny(t, ",\r\n\x00") {
			return nil, fmt.Errorf("tags must be at most 32 characters and cannot contain commas or line breaks")
		}
		key := strings.ToLower(t)
		if !seen[key] {
			seen[key] = true
			out = append(out, t)
		}
		if len(out) > 20 {
			return nil, fmt.Errorf("a VPS can have at most 20 tags")
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i]) < strings.ToLower(out[j]) })
	return out, nil
}

func (e *Engine) SetMachineOrganization(machineID, groupID string, tags []string, favorite bool) error {
	normalized, err := normalizeTags(tags)
	if err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.change(func(s *State) error {
		mi := machineIndex(s, machineID)
		if mi < 0 || s.Machines[mi].Demo {
			return fmt.Errorf("real provider VPS not found")
		}
		if groupID != "" {
			found := false
			for _, g := range s.Groups {
				if g.ID == groupID {
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("selected group does not exist")
			}
		}
		m := &s.Machines[mi]
		m.GroupID = groupID
		m.Tags = normalized
		m.Favorite = favorite
		addEvent(s, m.Name, "VPS organization", "GROUP / TAGS / FAVORITE UPDATED", time.Now().UTC())
		return nil
	})
}

func (e *Engine) SaveView(view SavedView) (string, error) {
	view.Name = strings.TrimSpace(view.Name)
	if view.Name == "" || len([]rune(view.Name)) > 48 {
		return "", fmt.Errorf("saved-view name must contain 1–48 characters")
	}
	if len(view.Query) > 256 || len(view.Tag) > 32 {
		return "", fmt.Errorf("saved-view search or tag filter is too long")
	}
	if view.StateFilter == "" {
		view.StateFilter = "ALL"
	}
	allowed := map[string]bool{"ALL": true, "RUNNING": true, "PAUSED": true, "STOPPED": true, "FAILED": true, "STALE": true}
	if !allowed[strings.ToUpper(view.StateFilter)] {
		return "", fmt.Errorf("unsupported saved-view state filter")
	}
	view.StateFilter = strings.ToUpper(view.StateFilter)
	view.ID = id()
	now := time.Now().UTC()
	view.CreatedAt, view.UpdatedAt = now, now
	e.mu.Lock()
	defer e.mu.Unlock()
	err := e.change(func(s *State) error {
		for _, existing := range s.SavedViews {
			if strings.EqualFold(existing.Name, view.Name) {
				return fmt.Errorf("a saved view named %q already exists", view.Name)
			}
		}
		if view.AccountID != "" && accountIndex(s, view.AccountID) < 0 {
			return fmt.Errorf("saved view references an unknown workspace")
		}
		if view.GroupID != "" {
			found := false
			for _, g := range s.Groups {
				if g.ID == view.GroupID {
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("saved view references an unknown group")
			}
		}
		s.SavedViews = append(s.SavedViews, view)
		addEvent(s, view.Name, "Save view", "CREATED", now)
		return nil
	})
	if err != nil {
		return "", err
	}
	return view.ID, nil
}

func (e *Engine) DeleteSavedView(viewID string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.change(func(s *State) error {
		for i := range s.SavedViews {
			if s.SavedViews[i].ID == viewID {
				name := s.SavedViews[i].Name
				s.SavedViews = append(s.SavedViews[:i], s.SavedViews[i+1:]...)
				addEvent(s, name, "Delete view", "DELETED", time.Now().UTC())
				return nil
			}
		}
		return fmt.Errorf("saved view not found")
	})
}

// IsMachineStale reports whether locally cached machine state is too old or uncertain
// to present as a current provider observation. The same rule is shared by dashboard,
// fleet health and saved/quick filters.
func IsMachineStale(m Machine, now time.Time) bool {
	return m.Uncertain || m.Seen.IsZero() || now.Sub(m.Seen) > 45*time.Second || strings.Contains(strings.ToLower(m.Health), "stale")
}

func FilterSavedView(s State, view SavedView, now time.Time) []Machine {
	out := make([]Machine, 0)
	groupNames := map[string]string{}
	for _, g := range s.Groups {
		groupNames[g.ID] = g.Name
	}
	pending := map[string]bool{}
	for _, op := range s.Operations {
		if activeOperation(op.State) {
			pending[op.MachineID] = true
		}
	}
	q := strings.ToLower(strings.TrimSpace(view.Query))
	tag := strings.ToLower(strings.TrimSpace(view.Tag))
	for _, m := range s.Machines {
		if m.Demo {
			continue
		}
		if view.AccountID != "" && m.Account != view.AccountID {
			continue
		}
		if view.GroupID != "" && m.GroupID != view.GroupID {
			continue
		}
		if view.FavoritesOnly && !m.Favorite {
			continue
		}
		if view.CooldownOnly && !m.CooldownUntil.After(now) {
			continue
		}
		if view.StaleOnly && !IsMachineStale(m, now) {
			continue
		}
		if view.PendingOnly && !pending[m.ID] {
			continue
		}
		if view.SSHReadyOnly && (m.SSHAlias == "" || m.SSHHost == "" || m.SSHCertificatePath == "") {
			continue
		}
		if tag != "" {
			found := false
			for _, t := range m.Tags {
				if strings.EqualFold(t, tag) {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}
		if view.StateFilter != "" && view.StateFilter != "ALL" {
			if view.StateFilter == "STALE" {
				if !IsMachineStale(m, now) {
					continue
				}
			} else if strings.ToUpper(m.State) != view.StateFilter {
				continue
			}
		}
		if q != "" {
			account := accountName(s, m.Account)
			group := groupNames[m.GroupID]
			searchable := strings.ToLower(m.Name + " " + m.ProviderID + " " + m.SSHAlias + " " + account + " " + group + " " + strings.Join(m.Tags, " "))
			if !strings.Contains(searchable, q) {
				continue
			}
		}
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

type FleetHealthSummary struct {
	Accounts, ConnectedAccounts, DisabledAccounts, DegradedAccounts int
	Machines, Running, Paused, Stale, Cooldown, PendingOperations   int
	SSHReady, SSHNeedsSetup, ExpiringCertificates                   int
}

func SummarizeFleet(s State, now time.Time) FleetHealthSummary {
	var out FleetHealthSummary
	out.Accounts = len(s.Accounts)
	for _, a := range s.Accounts {
		if !a.Enabled {
			out.DisabledAccounts++
			continue
		}
		health := strings.ToLower(a.Health)
		if a.LastSync.IsZero() || strings.Contains(health, "unavailable") || strings.Contains(health, "failed") || strings.Contains(health, "reconnect") || strings.Contains(health, "reconnecting") || a.RateLimitedUntil.After(now) {
			out.DegradedAccounts++
		} else {
			out.ConnectedAccounts++
		}
	}
	pending := map[string]bool{}
	for _, op := range s.Operations {
		if activeOperation(op.State) {
			pending[op.MachineID] = true
		}
	}
	for _, m := range s.Machines {
		if m.Demo {
			continue
		}
		out.Machines++
		if IsMachineStale(m, now) {
			out.Stale++
		}
		if m.CooldownUntil.After(now) {
			out.Cooldown++
		}
		if pending[m.ID] {
			out.PendingOperations++
		}
		if m.State == "RUNNING" {
			out.Running++
		}
		if m.State == "PAUSED" {
			out.Paused++
		}
		if m.SSHAlias != "" && m.SSHHost != "" && m.SSHCertificatePath != "" {
			out.SSHReady++
		} else {
			out.SSHNeedsSetup++
		}
		if !m.SSHCertificateExpiresAt.IsZero() && m.SSHCertificateExpiresAt.After(now) && m.SSHCertificateExpiresAt.Sub(now) <= SSHCertificateWarningWindow {
			out.ExpiringCertificates++
		}
	}
	return out
}

func NotificationEnabled(r NotificationRules, event string, now time.Time) bool {
	var enabled bool
	switch event {
	case "cooldown_start":
		enabled = r.CooldownStart
	case "cooldown_warning":
		enabled = r.CooldownWarning
	case "cooldown_end":
		enabled = r.CooldownEnd
	case "operation_success":
		enabled = r.OperationSuccess
	case "operation_failure":
		enabled = r.OperationFailure
	case "account_degraded":
		enabled = r.AccountDegraded
	case "certificate_expiry":
		enabled = r.CertificateExpiry
	case "resource_high":
		enabled = true // additionally gated by persisted IntelligenceSettings
	default:
		return false
	}
	if !enabled {
		return false
	}
	if !r.QuietHoursEnabled {
		return true
	}
	start, ok1 := parseClock(r.QuietStart)
	end, ok2 := parseClock(r.QuietEnd)
	if !ok1 || !ok2 || start == end {
		return true
	}
	loc := time.Local
	if r.TimeZone != "" && !strings.EqualFold(r.TimeZone, "Local") {
		if l, err := time.LoadLocation(r.TimeZone); err == nil {
			loc = l
		}
	}
	local := now.In(loc)
	current := local.Hour()*60 + local.Minute()
	if start < end {
		return !(current >= start && current < end)
	}
	return !(current >= start || current < end)
}

type SchedulePreview struct {
	MachineName, Workspace, Action, Recurrence, ProviderState string
	NextRun                                                   time.Time
	Eligible                                                  bool
	Reasons                                                   []string
}

// ScheduleTemplate is a safe, reusable preset. Templates only create saved schedules;
// they never run immediately and all provider preconditions are checked again at dispatch.
type ScheduleTemplate struct {
	ID, Name, Description, Action, Recurrence, TimeZone, LocalTime string
	Weekdays                                                       []time.Weekday
}

func BuiltInScheduleTemplates() []ScheduleTemplate {
	weekdays := []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday}
	return []ScheduleTemplate{
		{ID: "weekday-start", Name: "Weekday start", Description: "Resume Monday–Friday at 09:00 local time", Action: "Resume", Recurrence: "WEEKLY", TimeZone: "Local", LocalTime: "09:00", Weekdays: append([]time.Weekday(nil), weekdays...)},
		{ID: "weekday-stop", Name: "Weekday stop", Description: "Pause Monday–Friday at 18:00 local time", Action: "Pause", Recurrence: "WEEKLY", TimeZone: "Local", LocalTime: "18:00", Weekdays: append([]time.Weekday(nil), weekdays...)},
		{ID: "daily-start", Name: "Daily start", Description: "Resume every day at 08:00 local time", Action: "Resume", Recurrence: "DAILY", TimeZone: "Local", LocalTime: "08:00"},
		{ID: "daily-stop", Name: "Daily stop", Description: "Pause every day at 22:00 local time", Action: "Pause", Recurrence: "DAILY", TimeZone: "Local", LocalTime: "22:00"},
	}
}

func sameWeekdays(a, b []time.Weekday) bool {
	if len(a) != len(b) {
		return false
	}
	left := append([]time.Weekday(nil), a...)
	right := append([]time.Weekday(nil), b...)
	sort.Slice(left, func(i, j int) bool { return left[i] < left[j] })
	sort.Slice(right, func(i, j int) bool { return right[i] < right[j] })
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

// scheduleConflict detects duplicate or opposing actions scheduled for the same machine
// and wall-clock occurrence. Paused/cancelled schedules do not reserve a time slot.
func scheduleConflict(s State, candidate Task, ignoreID string) string {
	for _, existing := range s.Tasks {
		if existing.ID == ignoreID || existing.Machine != candidate.Machine || !existing.Enabled || existing.Paused {
			continue
		}
		er := strings.ToUpper(existing.Recurrence)
		cr := strings.ToUpper(candidate.Recurrence)
		if er == "" {
			er = "ONCE"
		}
		if cr == "" {
			cr = "ONCE"
		}
		conflict := false
		if er == "ONCE" && cr == "ONCE" {
			delta := existing.At.Sub(candidate.At)
			if delta < 0 {
				delta = -delta
			}
			conflict = delta < time.Minute
		} else if (er == "DAILY" || er == "WEEKLY") && (cr == "DAILY" || cr == "WEEKLY") && strings.EqualFold(existing.TimeZone, candidate.TimeZone) && existing.LocalTime == candidate.LocalTime {
			if er == "DAILY" || cr == "DAILY" {
				conflict = true // a daily schedule overlaps every selected weekly day
			} else {
				for _, day := range existing.Weekdays {
					for _, candidateDay := range candidate.Weekdays {
						if day == candidateDay {
							conflict = true
							break
						}
					}
					if conflict {
						break
					}
				}
			}
		}
		if conflict {
			name := existing.Name
			if name == "" {
				name = existing.Action + " schedule"
			}
			return name
		}
	}
	return ""
}

func (e *Engine) PreviewSchedule(mid, action, recurrence, zone, localTime string, weekdays []time.Weekday, now time.Time) (SchedulePreview, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	m, ok := Find(e.st, mid)
	if !ok || m.Demo {
		return SchedulePreview{}, fmt.Errorf("real provider VPS not found")
	}
	if action != "Pause" && action != "Resume" {
		return SchedulePreview{}, fmt.Errorf("unsupported action")
	}
	preview := SchedulePreview{MachineName: m.Name, Workspace: accountName(e.st, m.Account), Action: action, Recurrence: strings.ToUpper(recurrence), ProviderState: m.State, Eligible: true}
	if e.st.AutomationPaused {
		preview.Eligible = false
		preview.Reasons = append(preview.Reasons, "Global automation is paused")
	}
	if !e.liveWritesEnabled {
		preview.Eligible = false
		preview.Reasons = append(preview.Reasons, "Live writes are disabled for this session")
	}
	if m.Uncertain {
		preview.Eligible = false
		preview.Reasons = append(preview.Reasons, "Provider state is stale or uncertain")
	}
	if pendingForMachine(e.st, mid) {
		preview.Eligible = false
		preview.Reasons = append(preview.Reasons, "A lifecycle operation is already pending")
	}
	if action == "Pause" && m.State != "RUNNING" {
		preview.Eligible = false
		preview.Reasons = append(preview.Reasons, "Pause requires a verified RUNNING VPS")
	}
	if action == "Resume" && m.State != "PAUSED" {
		preview.Eligible = false
		preview.Reasons = append(preview.Reasons, "Resume requires a verified PAUSED VPS")
	}
	if action == "Resume" && m.CooldownUntil.After(now) {
		preview.Eligible = false
		preview.Reasons = append(preview.Reasons, "Provider cooldown is active until "+m.CooldownUntil.Local().Format(time.RFC3339))
	}
	ai := accountIndex(&e.st, m.Account)
	if ai < 0 || !e.st.Accounts[ai].Enabled || e.keys[m.Account] == "" {
		preview.Eligible = false
		preview.Reasons = append(preview.Reasons, "Workspace is disabled or must reconnect")
	}
	if ai >= 0 && e.st.Accounts[ai].RateLimitedUntil.After(now) {
		preview.Eligible = false
		preview.Reasons = append(preview.Reasons, "Workspace is rate-limited until "+e.st.Accounts[ai].RateLimitedUntil.Local().Format(time.RFC3339))
	}
	next, err := NextScheduledOccurrence(now, recurrence, zone, localTime, weekdays)
	if err != nil {
		return preview, err
	}
	preview.NextRun = next
	candidate := Task{Machine: mid, Action: action, At: next, Enabled: true, Recurrence: strings.ToUpper(recurrence), TimeZone: zone, LocalTime: localTime, Weekdays: append([]time.Weekday(nil), weekdays...)}
	if zone == "" {
		candidate.TimeZone = "Local"
	}
	if conflict := scheduleConflict(e.st, candidate, ""); conflict != "" {
		preview.Eligible = false
		preview.Reasons = append(preview.Reasons, "Conflicts with existing schedule: "+conflict)
	}
	return preview, nil
}

func ValidateProductState(s State) error {
	groupIDs := map[string]bool{}
	groupNames := map[string]bool{}
	for _, g := range s.Groups {
		if g.ID == "" || strings.TrimSpace(g.Name) == "" || len([]rune(g.Name)) > 48 || strings.ContainsAny(g.Name, "\r\n\x00") || len(g.Color) > 24 || groupIDs[g.ID] || groupNames[strings.ToLower(g.Name)] {
			return fmt.Errorf("invalid or duplicate VPS group")
		}
		groupIDs[g.ID] = true
		groupNames[strings.ToLower(g.Name)] = true
	}
	machineIDs := map[string]bool{}
	for _, m := range s.Machines {
		machineIDs[m.ID] = true
		if m.GroupID != "" && !groupIDs[m.GroupID] {
			return fmt.Errorf("VPS %q references an unknown group", m.Name)
		}
		if _, err := normalizeTags(m.Tags); err != nil {
			return err
		}
	}
	viewIDs, viewNames := map[string]bool{}, map[string]bool{}
	for _, v := range s.SavedViews {
		if v.ID == "" || strings.TrimSpace(v.Name) == "" || len([]rune(v.Name)) > 48 || strings.ContainsAny(v.Name, "\r\n\x00") || viewIDs[v.ID] || viewNames[strings.ToLower(v.Name)] || len(v.Query) > 256 || len(v.Tag) > 32 {
			return fmt.Errorf("invalid or duplicate saved view")
		}
		viewIDs[v.ID] = true
		viewNames[strings.ToLower(v.Name)] = true
		if v.AccountID != "" && accountIndex(&s, v.AccountID) < 0 {
			return fmt.Errorf("saved view references an unknown workspace")
		}
		if v.GroupID != "" && !groupIDs[v.GroupID] {
			return fmt.Errorf("saved view references an unknown group")
		}
		filter := strings.ToUpper(v.StateFilter)
		if filter != "" && filter != "ALL" && filter != "RUNNING" && filter != "PAUSED" && filter != "STOPPED" && filter != "FAILED" && filter != "STALE" {
			return fmt.Errorf("saved view has an unsupported state filter")
		}
	}
	if s.Intelligence.CPUWarningPct != 0 && (s.Intelligence.CPUWarningPct < 50 || s.Intelligence.CPUWarningPct > 100) {
		return fmt.Errorf("CPU resource alert threshold must be between 50 and 100 percent")
	}
	if s.Intelligence.MemoryWarningPct != 0 && (s.Intelligence.MemoryWarningPct < 50 || s.Intelligence.MemoryWarningPct > 100) {
		return fmt.Errorf("memory resource alert threshold must be between 50 and 100 percent")
	}
	if s.UpdateManifestURL != "" {
		if len(s.UpdateManifestURL) > 2048 {
			return fmt.Errorf("update manifest URL is too long")
		}
		u, err := url.Parse(s.UpdateManifestURL)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
			return fmt.Errorf("update manifest URL must be a valid HTTPS URL")
		}
	}
	if s.Notifications.WarningMinutes < 0 || s.Notifications.WarningMinutes > 1440 {
		return fmt.Errorf("notification warning interval is invalid")
	}
	if s.Notifications.QuietHoursEnabled {
		if _, ok := parseClock(s.Notifications.QuietStart); !ok {
			return fmt.Errorf("quiet-hours start is invalid")
		}
		if _, ok := parseClock(s.Notifications.QuietEnd); !ok {
			return fmt.Errorf("quiet-hours end is invalid")
		}
		if s.Notifications.TimeZone != "" && !strings.EqualFold(s.Notifications.TimeZone, "Local") {
			if _, err := time.LoadLocation(s.Notifications.TimeZone); err != nil {
				return fmt.Errorf("quiet-hours time zone is invalid")
			}
		}
	}
	return nil
}

func (e *Engine) SetIntelligenceSettings(settings IntelligenceSettings) error {
	if settings.CPUWarningPct < 50 || settings.CPUWarningPct > 100 {
		return fmt.Errorf("CPU warning threshold must be between 50 and 100 percent")
	}
	if settings.MemoryWarningPct < 50 || settings.MemoryWarningPct > 100 {
		return fmt.Errorf("memory warning threshold must be between 50 and 100 percent")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.change(func(s *State) error {
		s.Intelligence = settings
		addEvent(s, "Fleet Intelligence", "Resource alert settings", fmt.Sprintf("CPU %d%% · Memory %d%% · Enabled %t", settings.CPUWarningPct, settings.MemoryWarningPct, settings.ResourceAlertsEnabled), time.Now().UTC())
		return nil
	})
}

func (e *Engine) SetUpdateManifestURL(value string) error {
	value = strings.TrimSpace(value)
	if value != "" {
		u, err := url.Parse(value)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || strings.ContainsAny(value, "\r\n\x00") {
			return fmt.Errorf("update manifest URL must be a valid HTTPS URL without embedded credentials")
		}
		if len(value) > 2048 {
			return fmt.Errorf("update manifest URL is too long")
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.change(func(s *State) error {
		s.UpdateManifestURL = value
		addEvent(s, "Application", "Update source", "UPDATED", time.Now().UTC())
		return nil
	})
}

func (e *Engine) SetNotificationRules(r NotificationRules) error {
	if r.WarningMinutes < 0 || r.WarningMinutes > 1440 {
		return fmt.Errorf("cooldown warning must be between 0 and 1440 minutes")
	}
	if r.QuietHoursEnabled {
		if _, ok := parseClock(r.QuietStart); !ok {
			return fmt.Errorf("quiet-hours start must use HH:MM")
		}
		if _, ok := parseClock(r.QuietEnd); !ok {
			return fmt.Errorf("quiet-hours end must use HH:MM")
		}
		if r.TimeZone == "" {
			r.TimeZone = "Local"
		}
		if !strings.EqualFold(r.TimeZone, "Local") {
			if _, err := time.LoadLocation(r.TimeZone); err != nil {
				return fmt.Errorf("unknown IANA time zone %q", r.TimeZone)
			}
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.change(func(s *State) error {
		s.Notifications = r
		addEvent(s, "Settings", "Notification rules", "UPDATED", time.Now().UTC())
		return nil
	})
}

func parseClock(value string) (int, bool) {
	value = strings.TrimSpace(value)
	if len(value) != 5 || value[2] != ':' {
		return 0, false
	}
	h, errH := strconv.Atoi(value[:2])
	m, errM := strconv.Atoi(value[3:])
	if errH != nil || errM != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}

func (e *Engine) PreviewOneTimeSchedule(mid, action string, at, now time.Time) (SchedulePreview, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	m, ok := Find(e.st, mid)
	if !ok || m.Demo {
		return SchedulePreview{}, fmt.Errorf("real provider VPS not found")
	}
	if action != "Pause" && action != "Resume" {
		return SchedulePreview{}, fmt.Errorf("unsupported action")
	}
	if !at.After(now) {
		return SchedulePreview{}, fmt.Errorf("scheduled time must be in the future")
	}
	preview := SchedulePreview{MachineName: m.Name, Workspace: accountName(e.st, m.Account), Action: action, Recurrence: "ONCE", ProviderState: m.State, NextRun: at.UTC(), Eligible: true}
	if e.st.AutomationPaused {
		preview.Eligible = false
		preview.Reasons = append(preview.Reasons, "Global automation is paused")
	}
	if !e.liveWritesEnabled {
		preview.Eligible = false
		preview.Reasons = append(preview.Reasons, "Live writes are disabled for this session")
	}
	if m.Uncertain {
		preview.Eligible = false
		preview.Reasons = append(preview.Reasons, "Provider state is stale or uncertain")
	}
	if pendingForMachine(e.st, mid) {
		preview.Eligible = false
		preview.Reasons = append(preview.Reasons, "A lifecycle operation is already pending")
	}
	if action == "Pause" && m.State != "RUNNING" {
		preview.Eligible = false
		preview.Reasons = append(preview.Reasons, "Pause requires a verified RUNNING VPS")
	}
	if action == "Resume" && m.State != "PAUSED" {
		preview.Eligible = false
		preview.Reasons = append(preview.Reasons, "Resume requires a verified PAUSED VPS")
	}
	if action == "Resume" && m.CooldownUntil.After(now) {
		preview.Eligible = false
		preview.Reasons = append(preview.Reasons, "Provider cooldown is active until "+m.CooldownUntil.Local().Format(time.RFC3339))
	}
	ai := accountIndex(&e.st, m.Account)
	if ai < 0 || !e.st.Accounts[ai].Enabled || e.keys[m.Account] == "" {
		preview.Eligible = false
		preview.Reasons = append(preview.Reasons, "Workspace is disabled or must reconnect")
	}
	if ai >= 0 && e.st.Accounts[ai].RateLimitedUntil.After(now) {
		preview.Eligible = false
		preview.Reasons = append(preview.Reasons, "Workspace is rate-limited until "+e.st.Accounts[ai].RateLimitedUntil.Local().Format(time.RFC3339))
	}
	candidate := Task{Machine: mid, Action: action, At: at.UTC(), Enabled: true, Recurrence: "ONCE"}
	if conflict := scheduleConflict(e.st, candidate, ""); conflict != "" {
		preview.Eligible = false
		preview.Reasons = append(preview.Reasons, "Conflicts with existing schedule: "+conflict)
	}
	return preview, nil
}

func (e *Engine) MarkCertificateExpiryNotified(mid string, at time.Time) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.change(func(s *State) error {
		if i := machineIndex(s, mid); i >= 0 {
			s.Machines[i].SSHCertificateExpiryNotifiedAt = at.UTC()
			return nil
		}
		return fmt.Errorf("machine not found")
	})
}
