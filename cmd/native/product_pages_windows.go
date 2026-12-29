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
	"instabox.local/controlcenter/internal/intelligence"
	"instabox.local/controlcenter/internal/preflight"
	"instabox.local/controlcenter/internal/sshdiag"
	"instabox.local/controlcenter/internal/update"
)

func (a *UI) fleetHealth(s core.State, x, y, w int) {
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
	// Status bar: one compact row of tiles that never scrolls.
	cols := 9
	if w < 1100 {
		cols = 5
	}
	const gap = 8
	cw := (w - gap*(cols-1)) / cols
	for i, m := range metrics {
		xx := x + (i%cols)*(cw+gap)
		yy := y + (i/cols)*62
		a.panel(xx, yy, cw, 54)
		a.text(xx+10, yy+4, cw-16, 18, 9, true, p.muted, m.label)
		a.text(xx+10, yy+22, cw-16, 28, 18, true, m.color, m.value)
	}
	y += ((len(metrics)+cols-1)/cols)*62 + 6

	accounts := append([]core.Account(nil), s.Accounts...)
	sort.Slice(accounts, func(i, j int) bool { return strings.ToLower(accounts[i].Name) < strings.ToLower(accounts[j].Name) })

	type issue struct {
		m      core.Machine
		issues []string
	}
	var attention []issue
	for _, m := range s.Machines {
		if m.Demo {
			continue
		}
		issues := []string{}
		if core.IsMachineStale(m, now) {
			issues = append(issues, "STALE")
		}
		if m.CooldownUntil.After(now) {
			issues = append(issues, "COOLDOWN · "+core.CooldownRemaining(time.Until(m.CooldownUntil)))
		}
		if m.SSHAlias != "" && !m.SSHCertificateExpiresAt.IsZero() {
			if !m.SSHCertificateExpiresAt.After(now) {
				issues = append(issues, "SSH CERTIFICATE EXPIRED")
			} else if m.SSHCertificateExpiresAt.Sub(now) <= core.SSHCertificateWarningWindow {
				issues = append(issues, "SSH CERTIFICATE EXPIRING")
			}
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
		if len(issues) > 0 {
			attention = append(attention, issue{m, issues})
		}
	}

	drawWorkspaces := func(lx, lw, ly, lh int) {
		a.text(lx, ly, lw, 28, 17, true, p.fg, fmt.Sprintf("Workspace health · %d", len(accounts)))
		ly += 34
		lh -= 34
		if len(accounts) == 0 {
			a.panel(lx, ly, lw, 84)
			a.text(lx+14, ly+8, lw-28, 68, 13, false, p.muted, "No workspaces connected. Add an InstaBox API key in Accounts to begin monitoring real provider inventory.")
			return
		}
		start := a.listScrollKeyed("workspaces", lx, lw, ly, lh, len(accounts), 56)
		for _, ac := range accounts[start:] {
			if ly+52 > a.h-34-8 {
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
			a.panel(lx, ly, lw, 52)
			a.text(lx+12, ly+4, lw*2/3-16, 22, 13, true, p.fg, ac.Name)
			last := "Never synchronized"
			if !ac.LastSync.IsZero() {
				last = "Last sync " + ac.LastSync.Local().Format("2006-01-02 15:04:05")
			}
			a.text(lx+12, ly+26, lw*2/3-16, 20, 10, false, p.muted, last)
			a.text(lx+lw*2/3, ly+4, lw/3-12, 42, 11, true, color, status)
			ly += 56
		}
	}
	drawAttention := func(lx, lw, ly, lh int) {
		a.text(lx, ly, lw, 28, 17, true, p.fg, fmt.Sprintf("Machine attention · %d", len(attention)))
		ly += 34
		lh -= 34
		if len(attention) == 0 {
			a.text(lx+4, ly, lw-8, 26, 12, false, p.green, "No immediate fleet-health issues detected in the latest locally available state.")
			return
		}
		start := a.listScrollKeyed("machines", lx, lw, ly, lh, len(attention), 48)
		for _, it := range attention[start:] {
			if ly+44 > a.h-34-8 {
				break
			}
			m := it.m
			a.panel(lx, ly, lw, 44)
			a.text(lx+10, ly, lw/3, 44, 12, true, p.fg, m.Name)
			a.text(lx+lw/3, ly, lw*2/3-12, 44, 11, false, p.amber, strings.Join(it.issues, " · "))
			a.click(lx, ly, lw, 44, func() {
				a.selected = m.ID
				a.selectedGroup = m.GroupID
				a.organizationTags = strings.Join(m.Tags, ", ")
				a.page = "VPS details"
				a.scroll = 0
			})
			ly += 48
		}
	}
	avail := a.h - 34 - 8 - y
	if w >= 900 {
		colW := (w - 16) / 2
		drawWorkspaces(x, colW, y, avail)
		drawAttention(x+colW+16, w-colW-16, y, avail)
	} else {
		half := avail / 2
		drawWorkspaces(x, w, y, half-6)
		drawAttention(x, w, y+half+6, half-6)
	}
}

func (a *UI) organization(s core.State, x, y, w int) {
	p := a.palette
	machines := core.Filter(s, "", "ALL", true)
	if a.selected == "" && len(machines) > 0 {
		a.selected = machines[0].ID
	}
	m, ok := core.Find(s, a.selected)
	if ok && a.selectedGroup == "" {
		a.selectedGroup = m.GroupID
	}
	// Two columns that always fit the page. Only the lists scroll.
	colW := (w - 16) / 2
	rx := x + colW + 16
	rw := w - colW - 16
	bottom := a.h - 34 - 8

	// ---- Left: groups
	ly := y
	a.input(x, ly, colW-156, "New group name", a.newGroupName, "newGroupName")
	a.button(x+colW-144, ly+26, 144, 36, "Create group", true, func() {
		id, err := a.e.CreateGroup(a.newGroupName, "indigo")
		a.result(err, "Group created")
		if err == nil {
			a.selectedGroup = id
			a.newGroupName = ""
		}
	})
	ly += 76
	a.text(x, ly, colW, 24, 15, true, p.fg, fmt.Sprintf("Groups · %d", len(s.Groups)))
	ly += 28
	if len(s.Groups) == 0 {
		a.text(x+4, ly, colW-8, 44, 11, false, p.muted, "No groups yet. Create one above, for example Production, Development or Research.")
	} else {
		start := a.listScrollKeyed("groups", x, colW, ly, bottom-ly, len(s.Groups), 40)
		for _, g := range s.Groups[start:] {
			if ly+36 > bottom {
				break
			}
			g := g
			a.panel(x, ly, colW, 36)
			if a.selectedGroup == g.ID {
				a.roundBox(x+2, ly+2, colW-4, 32, 6, p.selected, p.accent)
			}
			a.text(x+10, ly, colW-290, 36, 12, true, p.fg, g.Name)
			a.click(x+2, ly+2, colW-296, 32, func() { a.selectedGroup = g.ID; a.newGroupName = g.Name })
			a.button(x+colW-282, ly+4, 84, 28, "Rename", false, func() {
				if strings.TrimSpace(a.newGroupName) == "" {
					a.notice = "Enter a new group name above."
					return
				}
				a.result(a.e.RenameGroup(g.ID, a.newGroupName), "Group renamed")
			})
			a.button(x+colW-192, ly+4, 92, 28, "Assign VPS", false, func() {
				if !ok {
					a.notice = "Select a VPS first."
					return
				}
				err := a.e.SetMachineOrganization(m.ID, g.ID, m.Tags, m.Favorite)
				a.result(err, "Assigned "+m.Name+" to "+g.Name)
			})
			a.button(x+colW-94, ly+4, 86, 28, "Delete", false, func() {
				a.ask("Delete group '"+g.Name+"'? VPS records, tags and history will be preserved.", func() {
					a.result(a.e.DeleteGroup(g.ID), "Group deleted")
					if a.selectedGroup == g.ID {
						a.selectedGroup = ""
					}
				})
			})
			ly += 40
		}
	}

	// ---- Right: selected VPS, tags, saved views
	ry := y
	a.text(rx, ry, rw, 24, 15, true, p.fg, "Selected VPS")
	ry += 28
	if !ok {
		a.panel(rx, ry, rw, 72)
		a.text(rx+12, ry+8, rw-24, 56, 12, false, p.muted, "Connect and synchronize a workspace, then select a machine from All machines.")
		return
	}
	a.panel(rx, ry, rw, 54)
	a.text(rx+12, ry+3, rw-24, 24, 14, true, p.fg, m.Name)
	a.text(rx+12, ry+28, rw-24, 20, 10, false, p.muted, "Workspace: "+core.AccountName(s, m.Account)+" · Provider ID: "+m.ProviderID)
	ry += 62
	tagValue := a.organizationTags
	if tagValue == "" && len(m.Tags) > 0 {
		tagValue = strings.Join(m.Tags, ", ")
		a.organizationTags = tagValue
	}
	a.input(rx, ry, rw-156, "Tags (comma separated, max 20)", tagValue, "organizationTags")
	favLabel := "☆ Favorite"
	if m.Favorite {
		favLabel = "★ Favorited"
	}
	a.button(rx+rw-144, ry+26, 144, 36, favLabel, m.Favorite, func() {
		a.result(a.e.SetMachineOrganization(m.ID, m.GroupID, m.Tags, !m.Favorite), "Favorite setting updated")
	})
	ry += 72
	a.button(rx, ry, rw/2-4, 34, "Save tags", true, func() {
		tags := strings.Split(a.organizationTags, ",")
		a.result(a.e.SetMachineOrganization(m.ID, m.GroupID, tags, m.Favorite), "VPS tags saved")
	})
	a.button(rx+rw/2+4, ry, rw/2-4, 34, "Clear tags", false, func() {
		a.organizationTags = ""
		a.result(a.e.SetMachineOrganization(m.ID, m.GroupID, nil, m.Favorite), "VPS tags cleared")
	})
	ry += 46
	a.text(rx, ry, rw, 24, 15, true, p.fg, "Saved views")
	ry += 28
	a.input(rx, ry, rw/2-4, "View name", a.savedViewName, "savedViewName")
	a.input(rx+rw/2+4, ry, rw/2-4, "Optional tag filter", a.viewTag, "viewTag")
	ry += 68
	viewToggles := []struct {
		label string
		value bool
		set   func()
	}{
		{"Favorites", a.viewFavoritesOnly, func() { a.viewFavoritesOnly = !a.viewFavoritesOnly }},
		{"Cooldown", a.viewCooldownOnly, func() { a.viewCooldownOnly = !a.viewCooldownOnly }},
		{"Stale", a.viewStaleOnly, func() { a.viewStaleOnly = !a.viewStaleOnly }},
		{"Pending", a.viewPendingOnly, func() { a.viewPendingOnly = !a.viewPendingOnly }},
		{"SSH ready", a.viewSSHReadyOnly, func() { a.viewSSHReadyOnly = !a.viewSSHReadyOnly }},
	}
	tw := (rw - 32) / 5
	for i, toggle := range viewToggles {
		t := toggle
		a.button(rx+i*(tw+8), ry, tw, 28, t.label, t.value, t.set)
	}
	ry += 36
	a.button(rx, ry, rw, 34, "Save current search as view", true, func() {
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
	ry += 42
	if len(s.SavedViews) == 0 {
		a.text(rx+4, ry, rw-8, 25, 11, false, p.muted, "No saved views yet.")
		return
	}
	vstart := a.listScrollKeyed("views", rx, rw, ry, bottom-ry, len(s.SavedViews), 40)
	for _, v := range s.SavedViews[vstart:] {
		if ry+36 > bottom {
			break
		}
		v := v
		a.panel(rx, ry, rw, 36)
		detail := v.StateFilter + " · " + v.Query
		if v.FavoritesOnly {
			detail += " · favorites"
		}
		if v.Tag != "" {
			detail += " · tag " + v.Tag
		}
		a.text(rx+10, ry, rw/2-100, 36, 12, true, p.fg, v.Name)
		a.text(rx+rw/2-90, ry, rw/2-90, 36, 10, false, p.muted, detail)
		a.button(rx+rw-180, ry+4, 82, 28, "Apply", true, func() {
			a.activeSavedView = v.ID
			a.machineQuickFilter = ""
			a.query = ""
			a.filter = "ALL"
			a.page = "VPS management"
			a.scroll = 0
		})
		a.button(rx+rw-92, ry+4, 84, 28, "Delete", false, func() { a.result(a.e.DeleteSavedView(v.ID), "Saved view deleted") })
		ry += 40
	}
}

func (a *UI) sshDiagnostics(s core.State, x, y, w int) {
	p := a.palette
	machines := core.Filter(s, a.sshQuery, "ALL", true)
	if a.selected == "" && len(machines) > 0 {
		a.selected = machines[0].ID
	}
	m, ok := core.Find(s, a.selected)
	a.note(x, y, w, 36, 11, false, p.muted, "Checks the local OpenSSH client, alias resolution, identity/certificate files, gateway DNS and TCP reachability. It never reads private-key contents or attempts an SSH login.")
	y += 42
	if !ok || m.Demo {
		a.panel(x, y, w, 72)
		a.text(x+14, y+10, w-28, 52, 13, false, p.muted, "Select a real VPS with an SSH alias from Aliases or All machines.")
		return
	}
	a.panel(x, y, w, 62)
	diagTitle := m.Name
	if m.SSHAlias != "" {
		diagTitle += " · " + m.SSHAlias
	}
	diagMeta := "Workspace: " + core.AccountName(s, m.Account)
	if m.SSHHost != "" {
		diagMeta += " · Gateway: " + m.SSHHost
	} else {
		diagMeta += " · No SSH certificate issued yet"
	}
	a.text(x+12, y+5, w-24, 24, 14, true, p.fg, diagTitle)
	a.text(x+12, y+31, w-24, 24, 10, false, p.muted, diagMeta)
	y += 72
	diagLabel := "Run SSH diagnostics"
	if a.sshDiagnosticBusy {
		diagLabel = "Running diagnostics…"
	}
	sshActions := []struct {
		label   string
		primary bool
		run     func()
	}{
		{diagLabel, true, func() { a.startSSHDiagnostics(m) }},
		{"Connection center", false, func() { a.page = "SSH connection center"; a.scroll = 0 }},
		{"Connect now", false, func() {
			if err := a.openSSHExecutable(m.SSHAlias); err != nil {
				a.notice = err.Error()
			} else {
				a.notice = "Opened one SSH terminal for " + m.SSHAlias
			}
		}},
	}
	actionCols := 3
	if w < 560 {
		actionCols = 2
	}
	actionGap := 8
	actionW := (w - actionGap*(actionCols-1)) / actionCols
	for i, action := range sshActions {
		action := action
		a.button(x+(i%actionCols)*(actionW+actionGap), y+(i/actionCols)*40, actionW, 36, action.label, action.primary, action.run)
	}
	y += ((len(sshActions)+actionCols-1)/actionCols)*40 + 10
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
	start := a.listScrollIn(x, w, y, a.h-34-8-y, len(r.Checks), 42)
	for _, check := range r.Checks[start:] {
		if y+39 > a.h-34-8 {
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

func ptrPreflight(r preflight.Report) *preflight.Report { return &r }

func (a *UI) stageSignedUpdate(m update.Manifest) {
	if a.updateDownloadBusy {
		return
	}
	if a.updateResult == nil || !a.updateResult.Newer || a.updateResult.Manifest.SHA256 != m.SHA256 {
		a.updateDownloadStatus = "Check for a newer signed release before downloading."
		return
	}
	if err := update.ValidateManifest(m); err != nil {
		a.updateDownloadStatus = "Signed release metadata is invalid: " + err.Error()
		return
	}
	version := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' {
			return r
		}
		return '_'
	}, m.Version)
	if version == "" {
		a.updateDownloadStatus = "The signed release version cannot be used as a staging filename."
		return
	}
	stagingDir := filepath.Join(a.dir, "updates")
	destination := filepath.Join(stagingDir, fmt.Sprintf("InstaBoxControlCenter_v%s_%s.exe", version, strings.ToLower(m.SHA256[:12])))
	a.updateDownloadBusy = true
	a.updateDownloaded, a.updateDownloadTotal = 0, m.SizeBytes
	a.updateDownloadStatus = "Preparing secure update download…"
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		err := update.DownloadArtifact(ctx, nil, m.URL, destination, m.SHA256, m.SizeBytes, func(downloaded, total int64) {
			select {
			case a.uiMsg <- fmt.Sprintf("UPDATE_PROGRESS|%d|%d", downloaded, total):
			default:
			}
		})
		payload := struct {
			Path  string `json:"path"`
			Error string `json:"error"`
		}{Path: destination}
		if err != nil {
			payload.Path = ""
			payload.Error = err.Error()
		}
		b, _ := json.Marshal(payload)
		// The timer drains uiMsg while the window is active. Keep the final result
		// delivery reliable rather than dropping it behind progress notifications.
		select {
		case a.uiMsg <- "UPDATE_DOWNLOAD|" + string(b):
		case <-time.After(5 * time.Second):
		}
	}()
}

func (a *UI) diagnosticsAndUpdates(s core.State, x, y, w int) {
	y -= a.scroll
	p := a.palette
	a.panel(x, y, w, 100)
	a.text(x+14, y+6, w-28, 24, 16, true, p.fg, "Local system preflight")
	a.text(x+14, y+31, w-28, 20, 10, false, p.muted, "Read-only checks for local storage, state references, automation consistency, pending operations and OpenSSH. No provider requests or VPS actions.")
	a.button(x+14, y+58, 184, 32, "Run local checks", true, func() {
		state, persistenceErr := a.e.Snapshot()
		_, sshErr := sshdiag.FindOpenSSH("ssh")
		a.preflightReport = ptrPreflight(preflight.Run(preflight.Options{State: state, Now: time.Now().UTC(), DataDir: a.dir, PersistenceError: persistenceErr, OpenSSHAvailable: sshErr == nil, SSHConfigPath: a.sshConfigPath}))
		if a.preflightReport.Failed > 0 {
			a.notice = fmt.Sprintf("Preflight completed: %d failed, %d warnings", a.preflightReport.Failed, a.preflightReport.Warnings)
		} else if a.preflightReport.Warnings > 0 {
			a.notice = fmt.Sprintf("Preflight completed: %d passed, %d warnings", a.preflightReport.Passed, a.preflightReport.Warnings)
		} else {
			a.notice = fmt.Sprintf("Preflight passed: %d local checks", a.preflightReport.Passed)
		}
	})
	y += 112
	if a.preflightReport != nil {
		statusColor := p.green
		if a.preflightReport.Failed > 0 {
			statusColor = p.red
		} else if a.preflightReport.Warnings > 0 {
			statusColor = p.amber
		}
		a.panel(x, y, w, 34+len(a.preflightReport.Checks)*25)
		a.text(x+12, y+4, w-24, 22, 11, true, statusColor, fmt.Sprintf("%d PASSED  ·  %d WARNINGS  ·  %d FAILED", a.preflightReport.Passed, a.preflightReport.Warnings, a.preflightReport.Failed))
		cy := y + 30
		for _, check := range a.preflightReport.Checks {
			color := p.green
			if check.Status == "WARN" {
				color = p.amber
			} else if check.Status == "FAIL" {
				color = p.red
			} else if check.Status == "INFO" {
				color = p.muted
			}
			a.text(x+12, cy, 116, 22, 9, true, color, check.Status+" · "+check.Name)
			a.text(x+132, cy, w-144, 22, 9, false, p.muted, check.Detail)
			cy += 25
		}
		y += 42 + len(a.preflightReport.Checks)*25
	}
	a.panel(x, y, w, 78)
	a.text(x+14, y+7, w-28, 25, 17, true, p.fg, "Privacy-safe diagnostics")
	a.text(x+14, y+36, w-28, 34, 11, false, p.muted, "Export a support bundle with versions, workspace health, fingerprinted operation IDs and anonymized recent events. Credentials, email addresses and private-key material are excluded.")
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
	a.text(x+12, y+7, w-24, 54, 11, false, p.muted, "Review the JSON before sharing it. Workspace and machine identifiers are fingerprinted; emails, access tokens, URLs with credentials and PEM material are redacted.")
	y += 80
	a.text(x, y, w, 25, 16, true, p.fg, "Application update manager · v"+core.Version)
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
		a.panel(x, y, w, 142)
		a.text(x+12, y+6, w-24, 24, 14, true, p.fg, "Signed release v"+m.Version+" · "+m.Channel)
		published := "Published: " + m.PublishedAt.Local().Format("2006-01-02 15:04")
		if m.SizeBytes > 0 {
			published += fmt.Sprintf(" · %.1f MiB", float64(m.SizeBytes)/(1<<20))
		}
		a.text(x+12, y+32, w-24, 22, 10, false, p.muted, published+" · SHA-256: "+m.SHA256)
		if m.Notes != "" {
			a.text(x+12, y+54, w-24, 22, 10, false, p.muted, m.Notes)
		}
		copyW, downloadW, folderW := 126, 164, 148
		if w < 560 {
			copyW, downloadW, folderW = 108, 146, 126
		}
		a.button(x+12, y+82, copyW, 28, "Copy SHA-256", false, func() { a.result(a.copyClipboard(m.SHA256), "Release SHA-256 copied") })
		downloadLabel := "Download & verify"
		if a.updateDownloadBusy {
			downloadLabel = "Downloading…"
		} else if !a.updateResult.Newer {
			downloadLabel = "Already current"
		}
		a.button(x+20+copyW, y+82, downloadW, 28, downloadLabel, a.updateResult.Newer && !a.updateDownloadBusy, func() { a.stageSignedUpdate(m) })
		a.button(x+28+copyW+downloadW, y+82, folderW, 28, "Open staging folder", false, func() {
			folder := filepath.Join(a.dir, "updates")
			if err := os.MkdirAll(folder, 0700); err != nil {
				a.notice = "Could not open update staging folder: " + err.Error()
				return
			}
			call(syscall.NewLazyDLL("shell32.dll"), "ShellExecuteW", a.hwnd, W("open"), W(folder), 0, 0, 1)
		})
		a.button(x+12, y+112, 190, 24, "Verify another downloaded EXE", false, func() {
			path := chooseExecutableFile(a.hwnd, a.dir)
			if path == "" {
				return
			}
			if err := update.VerifyWindowsAMD64Artifact(path, m.SHA256); err != nil {
				a.notice = "Artifact verification failed: " + err.Error()
			} else {
				a.notice = "Downloaded executable SHA-256 and Windows x64 PE format match the signed release manifest."
			}
		})
		y += 152
	}
	if a.updateDownloadStatus != "" {
		statusColor := p.accent
		if strings.Contains(strings.ToLower(a.updateDownloadStatus), "failed") || strings.Contains(strings.ToLower(a.updateDownloadStatus), "invalid") {
			statusColor = p.red
		} else if a.updateStagedPath != "" {
			statusColor = p.green
		}
		a.panel(x, y, w, 58)
		statusText := a.updateDownloadStatus
		if a.updateStagedPath != "" {
			statusText += " · " + filepath.Base(a.updateStagedPath)
		}
		a.text(x+12, y+4, w-24, 44, 10, false, statusColor, statusText)
		if a.updateDownloadBusy && a.updateDownloadTotal > 0 {
			fraction := float64(a.updateDownloaded) / float64(a.updateDownloadTotal)
			if fraction < 0 {
				fraction = 0
			}
			if fraction > 1 {
				fraction = 1
			}
			a.roundBox(x+12, y+48, w-24, 4, 2, p.edge, p.edge)
			a.roundBox(x+12, y+48, int(float64(w-24)*fraction), 4, 2, p.accent, p.accent)
		}
		y += 66
	}
	a.panel(x, y, w, 76)
	a.note(x+12, y+6, w-24, 64, 10, false, p.amber, "Before installing, create an encrypted migration backup. Updates are downloaded only from the signed HTTPS manifest, checked against its SHA-256 and validated as Windows x64 PE files. The running EXE is never replaced automatically; close Control Center and launch the verified staged installer manually.")
	a.pageContentBottom = y + 84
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

func (a *UI) fleetIntelligence(s core.State, x, y, w int) {
	p := a.palette
	y -= a.scroll
	now := time.Now().UTC()
	report := intelligence.Analyze(s, now)

	a.text(x, y, w, 30, 11, false, p.muted, "Readiness starts at 100; visible deductions explain each score. Runtime comparisons use recorded sessions, not provider billing.")
	y += 38

	cards := []struct {
		label, value string
		color        uint32
	}{
		{"AVERAGE READINESS", "—", p.accent},
		{"HEALTHY VPS", fmt.Sprint(report.Healthy), p.green},
		{"NEEDS ATTENTION", fmt.Sprint(report.Attention), p.amber},
		{"CRITICAL VPS", fmt.Sprint(report.Critical), p.red},
	}
	if len(report.Machines) > 0 {
		cards[0].value = fmt.Sprintf("%d / 100", report.OverallScore)
	}
	gap := 10
	cardW := (w - 3*gap) / 4
	for i, card := range cards {
		cx := x + i*(cardW+gap)
		a.panel(cx, y, cardW, 62)
		a.text(cx+10, y+5, cardW-20, 18, 9, true, p.muted, card.label)
		a.text(cx+10, y+23, cardW-20, 32, 21, true, card.color, card.value)
	}
	y += 72

	settings := s.Intelligence
	if settings.CPUWarningPct == 0 || settings.MemoryWarningPct == 0 {
		settings = core.DefaultIntelligenceSettings()
	}
	settingsPanelH := 102
	if w < 760 {
		settingsPanelH = 130
	}
	a.panel(x, y, w, settingsPanelH)
	a.text(x+12, y+7, w-24, 22, 14, true, p.fg, "Resource alert rules")
	stateLabel, stateColor := "ENABLED", p.green
	if !settings.ResourceAlertsEnabled {
		stateLabel, stateColor = "DISABLED", p.muted
	}
	a.statusPill(x+12, y+34, 104, 26, stateLabel, stateColor)
	if w >= 760 {
		a.text(x+130, y+34, 90, 26, 11, true, p.fg, fmt.Sprintf("CPU %d%%", settings.CPUWarningPct))
		a.button(x+220, y+32, 34, 28, "−", false, func() {
			next := settings
			next.CPUWarningPct = max(50, next.CPUWarningPct-5)
			a.result(a.e.SetIntelligenceSettings(next), "Resource thresholds saved")
		})
		a.button(x+258, y+32, 34, 28, "+", false, func() {
			next := settings
			next.CPUWarningPct = min(100, next.CPUWarningPct+5)
			a.result(a.e.SetIntelligenceSettings(next), "Resource thresholds saved")
		})
		a.text(x+314, y+34, 116, 26, 11, true, p.fg, fmt.Sprintf("Memory %d%%", settings.MemoryWarningPct))
		a.button(x+432, y+32, 34, 28, "−", false, func() {
			next := settings
			next.MemoryWarningPct = max(50, next.MemoryWarningPct-5)
			a.result(a.e.SetIntelligenceSettings(next), "Resource thresholds saved")
		})
		a.button(x+470, y+32, 34, 28, "+", false, func() {
			next := settings
			next.MemoryWarningPct = min(100, next.MemoryWarningPct+5)
			a.result(a.e.SetIntelligenceSettings(next), "Resource thresholds saved")
		})
		toggleX := x + w - 142
		toggleLabel := "Disable alerts"
		if settings.ResourceAlertsEnabled {
			toggleLabel = "Disable alerts"
		} else {
			toggleLabel = "Enable alerts"
		}
		a.button(toggleX, y+32, 130, 28, toggleLabel, !settings.ResourceAlertsEnabled, func() {
			next := settings
			next.ResourceAlertsEnabled = !next.ResourceAlertsEnabled
			a.result(a.e.SetIntelligenceSettings(next), "Resource alert state saved")
		})
	} else {
		a.text(x+126, y+34, 90, 24, 10, true, p.fg, fmt.Sprintf("CPU %d%%", settings.CPUWarningPct))
		a.button(x+216, y+32, 30, 26, "−", false, func() {
			next := settings
			next.CPUWarningPct = max(50, next.CPUWarningPct-5)
			a.result(a.e.SetIntelligenceSettings(next), "Resource thresholds saved")
		})
		a.button(x+250, y+32, 30, 26, "+", false, func() {
			next := settings
			next.CPUWarningPct = min(100, next.CPUWarningPct+5)
			a.result(a.e.SetIntelligenceSettings(next), "Resource thresholds saved")
		})
		a.text(x+12, y+68, 108, 24, 10, true, p.fg, fmt.Sprintf("Memory %d%%", settings.MemoryWarningPct))
		a.button(x+122, y+66, 30, 26, "−", false, func() {
			next := settings
			next.MemoryWarningPct = max(50, next.MemoryWarningPct-5)
			a.result(a.e.SetIntelligenceSettings(next), "Resource thresholds saved")
		})
		a.button(x+156, y+66, 30, 26, "+", false, func() {
			next := settings
			next.MemoryWarningPct = min(100, next.MemoryWarningPct+5)
			a.result(a.e.SetIntelligenceSettings(next), "Resource thresholds saved")
		})
		toggleX := x + w - 122
		toggleLabel := "Disable"
		if !settings.ResourceAlertsEnabled {
			toggleLabel = "Enable"
		}
		a.button(toggleX, y+66, 110, 26, toggleLabel, !settings.ResourceAlertsEnabled, func() {
			next := settings
			next.ResourceAlertsEnabled = !next.ResourceAlertsEnabled
			a.result(a.e.SetIntelligenceSettings(next), "Resource alert state saved")
		})
	}
	helpY := y + 66
	if w < 760 {
		helpY = y + 96
	}
	a.text(x+12, helpY, w-24, 30, 10, false, p.muted, "Resource alerts require two consecutive provider samples and are evaluated only while VPS Metrics is visible and foreground. No background polling.")
	y += settingsPanelH + 12

	// Export and navigation actions.
	a.button(x, y, 174, 32, "Export intelligence CSV", true, func() {
		path := filepath.Join(a.dir, "fleet-intelligence-"+time.Now().Format("20060102-150405")+".csv")
		f, err := os.Create(path)
		if err == nil {
			err = intelligence.WriteCSV(f, report)
			if closeErr := f.Close(); err == nil {
				err = closeErr
			}
		}
		a.result(err, "Fleet intelligence report exported: "+path)
	})
	a.button(x+184, y, 156, 32, "Workspace usage", false, func() { a.page = "Workspace usage"; a.scroll = 0 })
	a.button(x+350, y, 156, 32, "VPS Metrics", false, func() {
		for _, m := range s.Machines {
			if !m.Demo && m.State == "RUNNING" {
				a.selected = m.ID
				break
			}
		}
		a.page = "VPS metrics"
		a.scroll = 0
	})
	y += 44

	// Billing is deliberately provider-sourced only; tracked runtime is not converted to money.
	a.panel(x, y, w, 54)
	a.text(x+12, y+5, w-24, 20, 12, true, p.fg, "Billing and cost data")
	a.text(x+12, y+25, w-24, 24, 10, false, p.muted, "Runtime is application-tracked and is not billing. This release does not calculate dollar costs. Inspect provider-returned fields in Workspace Usage; no rate card or runtime-to-cost estimate is inferred.")
	y += 64

	a.text(x, y, w, 25, 16, true, p.fg, fmt.Sprintf("Smart alerts · %d findings", len(report.Alerts)))
	y += 30
	if len(report.Alerts) == 0 {
		a.panel(x, y, w, 56)
		message := "No current operational findings from the cached provider state. This does not replace a fresh workspace synchronization."
		color := p.green
		if len(report.Machines) == 0 {
			message = "No real provider VPS records are available. Connect and synchronize a workspace to generate findings."
			color = p.muted
		}
		a.text(x+12, y+6, w-24, 42, 11, false, color, message)
		y += 64
	} else {
		for _, alert := range report.Alerts {
			if y+54 >= 0 && y <= a.h-34 {
				color := p.muted
				if alert.Severity == "WARNING" {
					color = p.amber
				}
				if alert.Severity == "CRITICAL" {
					color = p.red
				}
				a.panel(x, y, w, 50)
				a.text(x+10, y+4, 82, 18, 9, true, color, alert.Severity)
				a.text(x+98, y+3, w-112, 19, 11, true, p.fg, alert.Title)
				a.text(x+98, y+22, w-112, 23, 9, false, p.muted, alert.Detail)
			}
			y += 54
		}
	}

	a.text(x, y, w, 25, 16, true, p.fg, "Workspace performance")
	y += 30
	if len(report.Workspaces) == 0 {
		a.panel(x, y, w, 54)
		a.text(x+12, y+7, w-24, 40, 11, false, p.muted, "Connect a provider workspace to generate fleet intelligence.")
		y += 62
	} else {
		for _, ws := range report.Workspaces {
			if y+58 >= 0 && y <= a.h-34 {
				status := "CONNECTED"
				statusColor := p.green
				if !ws.Enabled {
					status, statusColor = "DISABLED", p.muted
				} else if ws.RateLimited {
					status, statusColor = "RATE LIMITED", p.amber
				} else if ws.Stale > 0 || ws.Failed24h > 0 {
					status, statusColor = "NEEDS REVIEW", p.amber
				}
				a.panel(x, y, w, 54)
				a.text(x+10, y+4, w/3, 19, 11, true, p.fg, ws.Name)
				a.text(x+10, y+24, w/3, 21, 9, false, p.muted, fmt.Sprintf("%d VPS · %d running · %d paused", ws.Machines, ws.Running, ws.Paused))
				a.text(x+w/3, y+5, w/4, 19, 10, true, p.fg, "7d / prior 7d")
				a.text(x+w/3, y+25, w/4, 20, 9, false, p.muted, core.Duration(ws.Runtime7d)+" / "+core.Duration(ws.Previous7d))
				a.text(x+w*2/3, y+5, w/3-12, 19, 10, true, statusColor, status)
				a.text(x+w*2/3, y+25, w/3-12, 20, 9, false, p.muted, fmt.Sprintf("Stale %d · Pending %d · Failed 24h %d", ws.Stale, ws.Pending, ws.Failed24h))
			}
			y += 58
		}
	}

	a.text(x, y, w, 25, 16, true, p.fg, "VPS readiness and runtime comparison")
	y += 30
	if len(report.Machines) == 0 {
		a.panel(x, y, w, 54)
		a.text(x+12, y+7, w-24, 40, 11, false, p.muted, "No real provider VPS records are available yet.")
		y += 62
	} else {
		for _, m := range report.Machines {
			if y+68 >= 0 && y <= a.h-34 {
				color := p.green
				if m.Band == "Attention" {
					color = p.amber
				}
				if m.Band == "Critical" {
					color = p.red
				}
				a.panel(x, y, w, 64)
				a.text(x+10, y+4, w/4-12, 19, 11, true, p.fg, m.Name)
				a.text(x+10, y+25, w/4-12, 20, 9, false, p.muted, m.Account+" · "+m.State+" · "+m.Confidence)
				a.text(x+w/4, y+4, w/8, 19, 10, true, color, fmt.Sprintf("%d / 100", m.Score))
				a.text(x+w/4, y+25, w/8, 20, 9, false, color, m.Band)
				runtimeX := x + w*3/8
				runtimeW := w*3/8 - 8
				a.text(runtimeX, y+3, runtimeW, 17, 9, true, p.fg, "7d current / previous")
				a.text(runtimeX, y+18, runtimeW, 17, 8, false, p.muted, core.Duration(m.Runtime7d)+" / "+core.Duration(m.Previous7d))
				a.text(runtimeX, y+36, runtimeW, 17, 9, true, p.fg, "30d current / previous")
				a.text(runtimeX, y+49, runtimeW, 14, 8, false, p.muted, core.Duration(m.Runtime30d)+" / "+core.Duration(m.Previous30d))
				issueX := x + w*3/4
				a.text(issueX, y+4, w/4-12, 18, 9, true, p.fg, fmt.Sprintf("Failures 24h: %d", m.FailedOperations24h))
				reason := "No current score deductions"
				if len(m.Reasons) > 0 {
					reason = strings.Join(m.Reasons, " · ")
				}
				a.text(issueX, y+23, w/4-12, 38, 8, false, p.muted, reason)
			}
			y += 68
		}
	}
	a.text(x, y+4, w, 34, 9, false, p.muted, "Runtime comparisons use recorded application sessions and preserve their confidence limitations. Empty prior periods mean no recorded sessions, not zero provider billing. Health scores are explainable local readiness indicators.")
	y += 44
	a.pageContentBottom = y
}
