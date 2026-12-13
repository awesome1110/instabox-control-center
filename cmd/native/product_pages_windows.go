package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"instabox.local/controlcenter/internal/core"
	"instabox.local/controlcenter/internal/diagnostics"
	"instabox.local/controlcenter/internal/sshdiag"
	"instabox.local/controlcenter/internal/update"
)

func (a *UI) fleetHealth(s core.State, x, y, w int) {
	y -= a.scroll
	p := a.palette
	now := time.Now().UTC()
	h := core.SummarizeFleet(s, now)
	metrics := []struct {
		label, value string
		color        uint32
	}{
		{"WORKSPACES", fmt.Sprint(h.Accounts), p.fg},
		{"CONNECTED", fmt.Sprint(h.ConnectedAccounts), p.green},
		{"DEGRADED", fmt.Sprint(h.DegradedAccounts), p.amber},
		{"MACHINES", fmt.Sprint(h.Machines), p.fg},
		{"STALE", fmt.Sprint(h.Stale), p.amber},
		{"PENDING OPS", fmt.Sprint(h.PendingOperations), p.accent},
		{"COOLDOWN", fmt.Sprint(h.Cooldown), p.amber},
		{"SSH NOT READY", fmt.Sprint(h.SSHNeedsSetup), p.amber},
		{"CERTS EXPIRING", fmt.Sprint(h.ExpiringCertificates), p.red},
	}
	cols := 3
	cw := (w - 24) / cols
	for i, m := range metrics {
		xx := x + (i%cols)*(cw+12)
		yy := y + (i/cols)*78
		a.panel(xx, yy, cw, 68)
		a.text(xx+12, yy+5, cw-24, 19, 10, true, p.muted, m.label)
		a.text(xx+12, yy+25, cw-24, 34, 22, true, m.color, m.value)
	}
	y += 246
	a.text(x, y, w, 28, 18, true, p.fg, "Workspace health")
	y += 34
	if len(s.Accounts) == 0 {
		a.panel(x, y, w, 84)
		a.text(x+14, y+8, w-28, 68, 13, false, p.muted, "No workspaces connected. Add an InstaBox API key in Accounts to begin monitoring real provider inventory.")
		return
	}
	accounts := append([]core.Account(nil), s.Accounts...)
	sort.Slice(accounts, func(i, j int) bool { return strings.ToLower(accounts[i].Name) < strings.ToLower(accounts[j].Name) })
	for _, ac := range accounts {
		if y+58 > a.h-34 {
			break
		}
		status, color := ac.Health, p.green
		if !ac.Enabled {
			status, color = "Disabled", p.muted
		} else if ac.RateLimitedUntil.After(now) {
			status, color = "Rate limited until "+ac.RateLimitedUntil.Local().Format("15:04:05 MST"), p.amber
		} else if ac.LastSync.IsZero() || strings.Contains(strings.ToLower(ac.Health), "failed") || strings.Contains(strings.ToLower(ac.Health), "unavailable") || strings.Contains(strings.ToLower(ac.Health), "reconnect") {
			color = p.red
		}
		a.panel(x, y, w, 52)
		a.text(x+12, y+4, w/3, 22, 13, true, p.fg, ac.Name)
		last := "Never synchronized"
		if !ac.LastSync.IsZero() {
			last = "Last sync " + ac.LastSync.Local().Format("2006-01-02 15:04:05")
		}
		a.text(x+12, y+25, w/2, 20, 10, false, p.muted, last)
		a.text(x+w*2/3, y+4, w/3-12, 42, 11, true, color, status)
		y += 56
	}
	y += 8
	a.text(x, y, w, 28, 18, true, p.fg, "Machine attention")
	y += 34
	count := 0
	for _, m := range s.Machines {
		if m.Demo {
			continue
		}
		issues := []string{}
		if m.Uncertain || (!m.Seen.IsZero() && now.Sub(m.Seen) > 45*time.Second) {
			issues = append(issues, "STALE")
		}
		if m.CooldownUntil.After(now) {
			issues = append(issues, "COOLDOWN · "+core.CooldownRemaining(time.Until(m.CooldownUntil)))
		}
		if m.SSHAlias != "" && !m.SSHCertificateExpiresAt.IsZero() && m.SSHCertificateExpiresAt.Before(now.Add(24*time.Hour)) {
			issues = append(issues, "SSH CERTIFICATE EXPIRING")
		}
		if m.SSHAlias == "" {
			issues = append(issues, "SSH NOT CONFIGURED")
		}
		for _, op := range s.Operations {
			if op.MachineID == m.ID && (op.State == "INTERRUPTED" || op.State == "RECONCILIATION_REQUIRED" || op.State == "UNCERTAIN") {
				issues = append(issues, "OPERATION NEEDS REVIEW")
				break
			}
		}
		if len(issues) == 0 {
			continue
		}
		if y+48 > a.h-34 {
			break
		}
		a.panel(x, y, w, 44)
		a.text(x+10, y, w/3, 44, 12, true, p.fg, m.Name)
		a.text(x+w/3, y, w*2/3-12, 44, 11, false, p.amber, strings.Join(issues, " · "))
		a.click(x, y, w, 44, func() {
			a.selected = m.ID
			a.selectedGroup = m.GroupID
			a.organizationTags = strings.Join(m.Tags, ", ")
			a.page = "VPS details"
			a.scroll = 0
		})
		y += 48
		count++
	}
	if count == 0 {
		a.text(x+4, y, w-8, 26, 12, false, p.green, "No immediate fleet-health issues detected in the latest locally available state.")
	}
}

func (a *UI) organization(s core.State, x, y, w int) {
	y -= a.scroll
	p := a.palette
	machines := core.Filter(s, "", "ALL", true)
	if a.selected == "" && len(machines) > 0 {
		a.selected = machines[0].ID
	}
	m, ok := core.Find(s, a.selected)
	if ok && a.selectedGroup == "" {
		a.selectedGroup = m.GroupID
	}
	a.panel(x, y, w, 80)
	a.text(x+14, y+6, w-28, 25, 17, true, p.fg, "Organize your VPS fleet")
	a.text(x+14, y+34, w-28, 36, 11, false, p.muted, "Create groups, assign tags and favorites, then save reusable views. These labels are local metadata and never rename provider machines.")
	y += 92
	col := w/2 - 8
	a.input(x, y, col, "NEW GROUP NAME", a.newGroupName, "newGroupName")
	a.button(x+col+16, y+26, 140, 36, "Create group", true, func() {
		id, err := a.e.CreateGroup(a.newGroupName, "indigo")
		a.result(err, "Group created")
		if err == nil {
			a.selectedGroup = id
			a.newGroupName = ""
		}
	})
	y += 82
	a.text(x, y, w, 24, 15, true, p.fg, "Groups")
	y += 28
	if len(s.Groups) == 0 {
		a.text(x+4, y, w-8, 24, 11, false, p.muted, "No groups yet. Create one above, for example Production, Development or Research.")
		y += 28
	}
	for _, g := range s.Groups {
		if y+40 > a.h-34 {
			break
		}
		g := g
		a.panel(x, y, w, 36)
		if a.selectedGroup == g.ID {
			a.roundBox(x+2, y+2, w-4, 32, 6, p.selected, p.accent)
		}
		a.text(x+10, y, w/2, 36, 12, true, p.fg, g.Name)
		a.click(x+2, y+2, w/2-8, 32, func() { a.selectedGroup = g.ID; a.newGroupName = g.Name })
		a.button(x+w-390, y+4, 110, 28, "Rename", false, func() {
			if strings.TrimSpace(a.newGroupName) == "" {
				a.notice = "Enter a new group name above."
				return
			}
			a.result(a.e.RenameGroup(g.ID, a.newGroupName), "Group renamed")
		})
		a.button(x+w-270, y+4, 128, 28, "Assign selected", false, func() {
			if !ok {
				a.notice = "Select a VPS first."
				return
			}
			err := a.e.SetMachineOrganization(m.ID, g.ID, m.Tags, m.Favorite)
			a.result(err, "Assigned "+m.Name+" to "+g.Name)
		})
		a.button(x+w-132, y+4, 120, 28, "Delete group", false, func() {
			a.ask("Delete group '"+g.Name+"'? VPS records, tags and history will be preserved.", func() {
				a.result(a.e.DeleteGroup(g.ID), "Group deleted")
				if a.selectedGroup == g.ID {
					a.selectedGroup = ""
				}
			})
		})
		y += 40
	}
	y += 8
	a.text(x, y, w, 25, 15, true, p.fg, "Selected VPS")
	y += 28
	if !ok {
		a.panel(x, y, w, 72)
		a.text(x+12, y+8, w-24, 56, 12, false, p.muted, "Connect and synchronize a workspace, then select a real VPS from VPS management.")
		return
	}
	a.panel(x, y, w, 60)
	a.text(x+12, y+4, w-24, 23, 14, true, p.fg, m.Name)
	a.text(x+12, y+29, w-24, 22, 10, false, p.muted, "Workspace: "+core.AccountName(s, m.Account)+" · Provider ID: "+m.ProviderID)
	y += 70
	tagValue := a.organizationTags
	if tagValue == "" && len(m.Tags) > 0 {
		tagValue = strings.Join(m.Tags, ", ")
		a.organizationTags = tagValue
	}
	a.input(x, y, w-170, "TAGS (comma separated, max 20)", tagValue, "organizationTags")
	favLabel := "☆ Favorite"
	if m.Favorite {
		favLabel = "★ Favorited"
	}
	a.button(x+w-156, y+26, 144, 36, favLabel, m.Favorite, func() {
		a.result(a.e.SetMachineOrganization(m.ID, m.GroupID, m.Tags, !m.Favorite), "Favorite setting updated")
	})
	y += 82
	a.button(x, y, w/2-8, 36, "Save tags", true, func() {
		tags := strings.Split(a.organizationTags, ",")
		a.result(a.e.SetMachineOrganization(m.ID, m.GroupID, tags, m.Favorite), "VPS tags saved")
	})
	a.button(x+w/2+8, y, w/2-8, 36, "Clear tags", false, func() {
		a.organizationTags = ""
		a.result(a.e.SetMachineOrganization(m.ID, m.GroupID, nil, m.Favorite), "VPS tags cleared")
	})
	y += 48
	a.text(x, y, w, 25, 15, true, p.fg, "Saved views")
	y += 28
	a.input(x, y, w/2-8, "VIEW NAME", a.savedViewName, "savedViewName")
	a.input(x+w/2+8, y, w/2-8, "OPTIONAL TAG FILTER", a.viewTag, "viewTag")
	y += 72
	viewToggles := []struct {
		label string
		value bool
		set   func()
	}{
		{"Favorites", a.viewFavoritesOnly, func() { a.viewFavoritesOnly = !a.viewFavoritesOnly }},
		{"Cooldown", a.viewCooldownOnly, func() { a.viewCooldownOnly = !a.viewCooldownOnly }},
		{"Stale", a.viewStaleOnly, func() { a.viewStaleOnly = !a.viewStaleOnly }},
		{"Pending ops", a.viewPendingOnly, func() { a.viewPendingOnly = !a.viewPendingOnly }},
		{"SSH ready", a.viewSSHReadyOnly, func() { a.viewSSHReadyOnly = !a.viewSSHReadyOnly }},
	}
	tw := (w - 32) / 5
	for i, toggle := range viewToggles {
		t := toggle
		a.button(x+i*(tw+8), y, tw, 30, t.label, t.value, t.set)
	}
	y += 38
	a.button(x, y, w, 36, "Save current search as view", true, func() {
		view := core.SavedView{Name: a.savedViewName, Query: a.query, StateFilter: a.filter, Tag: strings.TrimSpace(a.viewTag), FavoritesOnly: a.viewFavoritesOnly, CooldownOnly: a.viewCooldownOnly, StaleOnly: a.viewStaleOnly, PendingOnly: a.viewPendingOnly, SSHReadyOnly: a.viewSSHReadyOnly}
		if selectedMachine, ok := core.Find(s, a.selected); ok {
			view.AccountID = selectedMachine.Account
			if a.selectedGroup != "" {
				view.GroupID = a.selectedGroup
			} else {
				view.GroupID = selectedMachine.GroupID
			}
		}
		_, err := a.e.SaveView(view)
		a.result(err, "Saved view created")
		if err == nil {
			a.savedViewName = ""
			a.viewTag = ""
			a.viewFavoritesOnly = false
			a.viewCooldownOnly = false
			a.viewStaleOnly = false
			a.viewPendingOnly = false
			a.viewSSHReadyOnly = false
		}
	})
	y += 46
	if len(s.SavedViews) == 0 {
		a.text(x+4, y, w-8, 25, 11, false, p.muted, "No saved views yet.")
		return
	}
	for _, v := range s.SavedViews {
		if y+40 > a.h-34 {
			break
		}
		v := v
		a.panel(x, y, w, 36)
		detail := v.StateFilter + " · " + v.Query
		if v.FavoritesOnly {
			detail += " · favorites"
		}
		if v.Tag != "" {
			detail += " · tag " + v.Tag
		}
		a.text(x+10, y, w/2, 36, 12, true, p.fg, v.Name)
		a.text(x+w/2, y, w/4, 36, 10, false, p.muted, detail)
		a.button(x+w-190, y+4, 88, 28, "Apply", true, func() {
			a.activeSavedView = v.ID
			a.query = ""
			a.filter = "ALL"
			a.page = "VPS management"
			a.scroll = 0
		})
		a.button(x+w-94, y+4, 82, 28, "Delete", false, func() { a.result(a.e.DeleteSavedView(v.ID), "Saved view deleted") })
		y += 40
	}
}

func (a *UI) sshDiagnostics(s core.State, x, y, w int) {
	y -= a.scroll
	p := a.palette
	machines := core.Filter(s, a.sshQuery, "ALL", true)
	if a.selected == "" && len(machines) > 0 {
		a.selected = machines[0].ID
	}
	m, ok := core.Find(s, a.selected)
	a.panel(x, y, w, 76)
	a.text(x+14, y+7, w-28, 24, 17, true, p.fg, "SSH connection diagnostics")
	a.text(x+14, y+34, w-28, 34, 11, false, p.muted, "Checks the local OpenSSH client, alias resolution, identity/certificate files, gateway DNS and TCP reachability. It never reads private-key contents or attempts an SSH login.")
	y += 88
	if !ok || m.Demo {
		a.panel(x, y, w, 72)
		a.text(x+14, y+10, w-28, 52, 13, false, p.muted, "Select a real VPS with an SSH alias from SSH aliases or VPS management.")
		return
	}
	a.panel(x, y, w, 62)
	a.text(x+12, y+5, w-24, 24, 14, true, p.fg, m.Name+" · "+m.SSHAlias)
	a.text(x+12, y+31, w-24, 24, 10, false, p.muted, "Workspace: "+core.AccountName(s, m.Account)+" · Gateway: "+m.SSHHost)
	y += 72
	if a.sshDiagnosticBusy {
		a.button(x, y, 190, 36, "Running diagnostics…", false, func() {})
	} else {
		a.button(x, y, 190, 36, "Run SSH diagnostics", true, func() {
			if m.SSHAlias == "" {
				a.notice = "This VPS has no SSH alias. Configure one in SSH aliases first."
				return
			}
			a.sshDiagnosticBusy = true
			midAlias := m.SSHAlias
			config := a.sshConfigPath
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
				defer cancel()
				report := sshdiag.Run(ctx, midAlias, config)
				b, _ := json.Marshal(report)
				select {
				case a.uiMsg <- "SSH_DIAG|" + string(b):
				default:
				}
			}()
		})
	}
	a.button(x+202, y, 145, 36, "Open SSH aliases", false, func() { a.page = "SSH aliases"; a.scroll = 0 })
	a.button(x+359, y, 150, 36, "Connect now", false, func() {
		if err := a.openSSHExecutable(m.SSHAlias); err != nil {
			a.notice = err.Error()
		} else {
			a.notice = "Opened one SSH terminal for " + m.SSHAlias
		}
	})
	y += 50
	if a.sshDiagnosticReport == nil {
		a.panel(x, y, w, 76)
		a.text(x+14, y+10, w-28, 56, 12, false, p.muted, "Run diagnostics to identify whether a failed SSH connection is caused by a missing alias, key file, expired certificate, gateway DNS, or network reachability.")
		return
	}
	r := a.sshDiagnosticReport
	if r.Alias != m.SSHAlias {
		a.text(x, y, w, 24, 11, false, p.amber, "The last report belongs to another alias. Run diagnostics again for the selected VPS.")
		return
	}
	a.text(x, y, w, 25, 12, false, p.muted, fmt.Sprintf("Resolved: %s@%s:%d · Checked %s", r.User, r.Host, r.Port, r.GeneratedAt.Local().Format("2006-01-02 15:04:05")))
	y += 29
	for _, check := range r.Checks {
		if y+43 > a.h-34 {
			break
		}
		color := p.green
		icon := "✓"
		if check.Status == "WARN" {
			color = p.amber
			icon = "!"
		}
		if check.Status == "FAIL" {
			color = p.red
			icon = "×"
		}
		if check.Status == "INFO" {
			color = p.muted
			icon = "i"
		}
		a.panel(x, y, w, 39)
		a.text(x+10, y, 22, 39, 15, true, color, icon)
		a.text(x+38, y+2, w/3-45, 35, 11, true, p.fg, check.Name)
		a.text(x+w/3, y+2, w*2/3-12, 35, 10, false, color, check.Detail)
		y += 42
	}
}

func (a *UI) diagnosticsAndUpdates(s core.State, x, y, w int) {
	y -= a.scroll
	p := a.palette
	a.panel(x, y, w, 78)
	a.text(x+14, y+7, w-28, 25, 17, true, p.fg, "Privacy-safe diagnostics")
	a.text(x+14, y+36, w-28, 34, 11, false, p.muted, "Export a support bundle with versions, workspace health, redacted operation IDs and recent events. API keys, private keys and certificates are excluded.")
	y += 90
	a.button(x, y, 220, 36, "Export redacted diagnostics", true, func() {
		state, _ := a.e.Snapshot()
		data, err := diagnostics.Build(state, time.Now().UTC(), core.Version)
		if err != nil {
			a.notice = err.Error()
			return
		}
		path := filepath.Join(a.dir, "diagnostics-"+time.Now().Format("20060102-150405")+".json")
		if err = os.WriteFile(path, data, 0600); err != nil {
			a.notice = "Diagnostics export failed: " + err.Error()
		} else {
			a.notice = "Redacted diagnostics exported: " + path
		}
	})
	a.button(x+232, y, 150, 36, "Open data folder", false, func() { call(syscall.NewLazyDLL("shell32.dll"), "ShellExecuteW", a.hwnd, W("open"), W(a.dir), 0, 0, 1) })
	y += 52
	a.panel(x, y, w, 68)
	a.text(x+12, y+7, w-24, 54, 11, false, p.muted, "Review the JSON before sharing it. Workspace and machine references are fingerprinted; recent event text is redacted for common token, password and PEM patterns.")
	y += 80
	a.text(x, y, w, 25, 16, true, p.fg, "Signed update channel")
	y += 28
	if a.updateManifestURL == "" {
		a.updateManifestURL = s.UpdateManifestURL
	}
	a.input(x, y, w, "HTTPS SIGNED MANIFEST URL", a.updateManifestURL, "updateManifestURL")
	y += 70
	a.button(x, y, 180, 36, "Save update source", false, func() {
		err := a.e.SetUpdateManifestURL(a.updateManifestURL)
		a.result(err, "Signed update source saved")
	})
	checkLabel := "Check signed update"
	if a.updateBusy {
		checkLabel = "Checking…"
	}
	a.button(x+192, y, 180, 36, checkLabel, true, func() {
		if a.updateBusy {
			return
		}
		if strings.TrimSpace(a.updateManifestURL) == "" {
			a.notice = "Enter an HTTPS signed manifest URL first."
			return
		}
		a.updateBusy = true
		manifestURL := a.updateManifestURL
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			result, err := update.Fetch(ctx, manifestURL, core.Version, nil)
			payload := struct {
				Result update.Result `json:"result"`
				Error  string        `json:"error"`
			}{Result: result}
			if err != nil {
				payload.Error = err.Error()
			}
			b, _ := json.Marshal(payload)
			select {
			case a.uiMsg <- "UPDATE_CHECK|" + string(b):
			default:
			}
		}()
	})
	y += 48
	status := a.updateStatus
	if status == "" {
		status = "Update checks are disabled until you configure an HTTPS manifest URL signed with this application's pinned Ed25519 release key."
	}
	a.panel(x, y, w, 74)
	a.text(x+12, y+7, w-24, 60, 11, false, p.accent, status)
	y += 84
	if a.updateResult != nil {
		m := a.updateResult.Manifest
		a.panel(x, y, w, 100)
		a.text(x+12, y+6, w-24, 24, 14, true, p.fg, "Signed release v"+m.Version+" · "+m.Channel)
		a.text(x+12, y+32, w-24, 30, 10, false, p.muted, "Published: "+m.PublishedAt.Local().Format("2006-01-02 15:04")+" · SHA-256: "+m.SHA256)
		copyW, openW, verifyW := 132, 150, 190
		if w < 560 {
			copyW, openW, verifyW = 108, 132, 160
		}
		a.button(x+12, y+65, copyW, 28, "Copy SHA-256", false, func() { a.result(a.copyClipboard(m.SHA256), "Release SHA-256 copied") })
		a.button(x+20+copyW, y+65, openW, 28, "Open signed download", true, func() { call(syscall.NewLazyDLL("shell32.dll"), "ShellExecuteW", a.hwnd, W("open"), W(m.URL), 0, 0, 1) })
		a.button(x+28+copyW+openW, y+65, verifyW, 28, "Verify downloaded EXE", false, func() {
			path := chooseExecutableFile(a.hwnd, a.dir)
			if path == "" {
				return
			}
			if err := update.VerifyArtifact(path, m.SHA256); err != nil {
				a.notice = "Artifact verification failed: " + err.Error()
			} else {
				a.notice = "Downloaded executable SHA-256 matches the signed release manifest."
			}
		})
		y += 110
	}
	a.panel(x, y, w, 60)
	a.text(x+12, y+7, w-24, 46, 10, false, p.amber, "Update verification checks a signed manifest and its declared SHA-256. This build does not silently replace the running EXE; download and verify release artifacts manually before installing.")
}

func (a *UI) notifyEvent(kind, title, message string) bool {
	if !a.notificationsEnabled {
		return false
	}
	s, _ := a.e.Snapshot()
	if core.NotificationEnabled(s.Notifications, kind, time.Now()) {
		a.notify(title, message)
		return true
	}
	return false
}

func (a *UI) openSSHExecutable(alias string) error {
	if strings.TrimSpace(alias) == "" {
		return fmt.Errorf("SSH alias is empty")
	}
	sshPath, err := sshdiag.FindOpenSSH("ssh")
	if err != nil {
		return fmt.Errorf("Windows OpenSSH Client is not installed: %w", err)
	}
	return exec.Command("cmd.exe", "/c", "start", "", sshPath, alias).Start()
}
