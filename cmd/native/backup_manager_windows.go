//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"instabox.local/controlcenter/internal/appmanage"
	"instabox.local/controlcenter/internal/core"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func (a *UI) refreshBackupCatalog(force bool) {
	if !force && !a.backupCatalogLoadedAt.IsZero() && time.Since(a.backupCatalogLoadedAt) < 15*time.Second {
		return
	}
	items, err := appmanage.ListDatabaseBackups(a.dir)
	if err != nil {
		a.backupCatalog = nil
		a.backupCatalogLoadedAt = time.Now()
		a.backupStatus = "Could not read local backup catalog: " + err.Error()
		return
	}
	a.backupCatalog = items
	a.backupCatalogLoadedAt = time.Now()
}

func (a *UI) persistBackupPolicy(next appmanage.Policy) error {
	if err := appmanage.SavePolicy(a.dir, next); err != nil {
		return err
	}
	a.backupPolicy = next
	a.backupPolicyLoaded = true
	return nil
}

func (a *UI) configureAutomaticBackups(enabled bool, intervalHours, retention int) {
	if a.backupBusy {
		a.backupStatus = "Wait for the current backup operation to finish before changing its policy."
		return
	}
	next, err := appmanage.Configure(a.backupPolicy, enabled, intervalHours, retention, time.Now().UTC())
	if err != nil {
		a.backupStatus = "Invalid backup policy: " + err.Error()
		return
	}
	if err = a.persistBackupPolicy(next); err != nil {
		a.backupStatus = "Could not save backup policy: " + err.Error()
		return
	}
	if enabled {
		a.backupStatus = fmt.Sprintf("Automatic database snapshots enabled · first snapshot due %s", next.NextRunAt.Local().Format("2006-01-02 15:04 MST"))
	} else {
		a.backupStatus = "Automatic database snapshots disabled. Existing backups were not changed."
	}
}

func (a *UI) maybeRunScheduledDatabaseBackup() {
	if !a.backupPolicyLoaded || a.backupBusy || !appmanage.Due(a.backupPolicy, time.Now().UTC()) {
		return
	}
	a.startDatabaseBackup("scheduled")
}

func (a *UI) startDatabaseBackup(reason string) {
	if a.backupBusy {
		return
	}
	a.backupBusy = true
	policy := a.backupPolicy
	a.backupStatus = "Creating a consistent local SQLite snapshot and verifying its integrity…"
	go func() {
		now := time.Now().UTC()
		item, err := appmanage.CreateDatabaseBackup(a.dir, now, a.e.Backup, a.e.VerifyBackup)
		deleted := 0
		if err == nil {
			var removed []string
			removed, err = appmanage.PruneAutomaticBackups(a.dir, policy.Retention)
			deleted = len(removed)
			if err == nil {
				policy = appmanage.RecordSuccess(policy, now)
			} else {
				policy = appmanage.RecordSuccess(policy, now)
				policy.LastError = "Snapshot was verified, but retention cleanup failed: " + err.Error()
			}
		} else {
			policy = appmanage.RecordFailure(policy, now, err)
		}
		if saveErr := appmanage.SavePolicy(a.dir, policy); saveErr != nil {
			if err == nil {
				err = fmt.Errorf("snapshot completed, but backup schedule could not be saved: %w", saveErr)
			} else {
				err = fmt.Errorf("%v; backup schedule save also failed: %w", err, saveErr)
			}
		}
		payload := struct {
			Policy  appmanage.Policy     `json:"policy"`
			Item    appmanage.BackupItem `json:"item"`
			Deleted int                  `json:"deleted"`
			Reason  string               `json:"reason"`
			Error   string               `json:"error"`
		}{Policy: policy, Item: item, Deleted: deleted, Reason: reason}
		if err != nil {
			payload.Error = err.Error()
		}
		data, _ := json.Marshal(payload)
		select {
		case a.uiMsg <- "AUTO_BACKUP|" + string(data):
		case <-time.After(15 * time.Second):
		}
	}()
}

func (a *UI) verifyNewestDatabaseBackup() {
	if a.backupBusy {
		return
	}
	a.refreshBackupCatalog(true)
	if len(a.backupCatalog) == 0 {
		a.backupStatus = "No local database snapshots are available to verify."
		return
	}
	item := a.backupCatalog[0]
	a.backupBusy = true
	a.backupStatus = "Verifying SQLite integrity and application state for " + item.Name + "…"
	go func() {
		err := appmanage.SQLiteHeaderValid(item.Path)
		if err == nil {
			err = a.e.VerifyBackup(item.Path)
		}
		payload := struct {
			Path  string `json:"path"`
			Error string `json:"error"`
		}{Path: item.Path}
		if err != nil {
			payload.Error = err.Error()
		}
		data, _ := json.Marshal(payload)
		select {
		case a.uiMsg <- "BACKUP_VERIFY|" + string(data):
		case <-time.After(15 * time.Second):
		}
	}()
}

func (a *UI) restoreNewestDatabaseBackup() {
	if a.backupBusy {
		return
	}
	a.refreshBackupCatalog(true)
	item, ok := appmanage.LatestRestorableBackup(a.backupCatalog)
	if !ok {
		a.backupStatus = "No user-created database snapshots are available. Safety snapshots are retained but are not selected automatically."
		return
	}
	message := "Restore the newest database-only snapshot?\n\n" + item.Name + "\nModified: " + item.Modified.Local().Format("2006-01-02 15:04 MST") + "\nSize: " + formatBackupSize(item.SizeBytes) + "\n\nA verified safety snapshot of the current database will be created first. This restore does not contain or replace API credentials or SSH private keys. Provider state will be reconciled after restore. Pending lifecycle operations may cause the restore to be rejected."
	a.ask(message, func() {
		if a.backupBusy {
			return
		}
		a.backupBusy = true
		a.backupStatus = "Verifying the selected snapshot and preparing a safety copy…"
		go func() {
			var safety string
			err := appmanage.SQLiteHeaderValid(item.Path)
			if err == nil {
				err = a.e.VerifyBackup(item.Path)
			}
			if err == nil {
				candidate := filepath.Join(a.dir, "pre-restore-"+time.Now().UTC().Format("20060102-150405")+".sqlite3")
				err = a.e.Backup(candidate)
				if err == nil {
					err = a.e.VerifyBackup(candidate)
				}
				if err == nil {
					safety = candidate
				}
			}
			if err == nil {
				err = a.e.Restore(item.Path)
			}
			payload := struct {
				Path   string `json:"path"`
				Safety string `json:"safety"`
				Error  string `json:"error"`
			}{Path: item.Path, Safety: safety}
			if err != nil {
				payload.Error = err.Error()
			}
			data, _ := json.Marshal(payload)
			select {
			case a.uiMsg <- "BACKUP_RESTORE|" + string(data):
			case <-time.After(15 * time.Second):
			}
		}()
	})
}

func formatBackupSize(size int64) string {
	if size < 1024 {
		return fmt.Sprintf("%d B", size)
	}
	if size < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(size)/1024)
	}
	return fmt.Sprintf("%.2f MB", float64(size)/(1024*1024))
}

func (a *UI) backupManager(_ core.State, x, y, w int) {
	p := a.palette
	y -= a.scroll
	a.refreshBackupCatalog(false)

	a.panel(x, y, w, 86)
	a.glyphCentered(x+12, y+10, 36, 34, 23, 0xE74E, p.accent)
	a.text(x+58, y+8, w-72, 25, 17, true, p.fg, "Backup & Restore Center")
	a.text(x+58, y+35, w-72, 42, 11, false, p.muted, "Manage local database snapshots, verify their integrity and restore safely. Full migration backups remain encrypted and manual.")
	y += 96

	policy := a.backupPolicy
	a.panel(x, y, w, 112)
	stateLabel, stateColor := "AUTOMATIC BACKUPS OFF", p.muted
	if policy.Enabled {
		stateLabel, stateColor = "AUTOMATIC BACKUPS ON", p.green
	}
	a.statusPill(x+12, y+10, 190, 27, stateLabel, stateColor)
	toggleLabel := "Enable automatic backups"
	if policy.Enabled {
		toggleLabel = "Disable automatic backups"
	}
	a.button(x+w-210, y+8, 196, 31, toggleLabel, policy.Enabled, func() {
		a.configureAutomaticBackups(!a.backupPolicy.Enabled, a.backupPolicy.IntervalHours, a.backupPolicy.Retention)
	})
	a.text(x+12, y+45, w-24, 22, 10, false, p.muted, "Interval")
	intervals := []int{6, 12, 24, 48}
	buttonW := min(78, max(58, (w-48)/4))
	for i, hours := range intervals {
		hours := hours
		label := fmt.Sprintf("%dh", hours)
		a.button(x+12+i*(buttonW+7), y+67, buttonW, 30, label, policy.IntervalHours == hours, func() {
			a.configureAutomaticBackups(a.backupPolicy.Enabled, hours, a.backupPolicy.Retention)
		})
	}
	y += 122

	a.panel(x, y, w, 91)
	a.text(x+12, y+7, w-24, 22, 12, true, p.fg, "Retention")
	a.text(x+12, y+30, w-24, 19, 10, false, p.muted, "Only automatic snapshots are pruned. Manual and pre-restore safety snapshots are never removed.")
	retentions := []int{3, 7, 14, 30}
	for i, count := range retentions {
		count := count
		bw := min(78, max(58, (w-48)/4))
		a.button(x+12+i*(bw+7), y+54, bw, 29, fmt.Sprintf("%d copies", count), policy.Retention == count, func() {
			a.configureAutomaticBackups(a.backupPolicy.Enabled, a.backupPolicy.IntervalHours, count)
		})
	}
	y += 101

	last := "Never"
	if !policy.LastSuccessAt.IsZero() {
		last = policy.LastSuccessAt.Local().Format("2006-01-02 15:04 MST")
	}
	next := "Not scheduled"
	if policy.Enabled && !policy.NextRunAt.IsZero() {
		next = policy.NextRunAt.Local().Format("2006-01-02 15:04 MST")
	}
	a.panel(x, y, w, 65)
	a.text(x+12, y+7, w/2-18, 21, 10, true, p.muted, "LAST VERIFIED SNAPSHOT")
	a.text(x+12, y+29, w/2-18, 25, 11, true, p.fg, last)
	a.text(x+w/2+4, y+7, w/2-18, 21, 10, true, p.muted, "NEXT AUTOMATIC SNAPSHOT")
	a.text(x+w/2+4, y+29, w/2-18, 25, 11, true, p.fg, next)
	y += 75

	if a.backupBusy {
		a.statusPill(x, y, min(w, 360), 28, "BACKUP OPERATION IN PROGRESS", p.accent)
	} else if a.backupStatus != "" {
		color := p.muted
		if strings.Contains(strings.ToLower(a.backupStatus), "failed") || strings.Contains(strings.ToLower(a.backupStatus), "could not") || strings.Contains(strings.ToLower(a.backupStatus), "needs attention") {
			color = p.amber
		}
		a.text(x, y, w, 30, 10, false, color, a.backupStatus)
	}
	y += 34

	if w >= 700 {
		a.button(x, y, 184, 36, "Create snapshot now", true, func() { a.startDatabaseBackup("manual") })
		a.button(x+194, y, 160, 36, "Verify newest", false, func() { a.verifyNewestDatabaseBackup() })
		a.button(x+364, y, 170, 36, "Restore newest", false, func() { a.restoreNewestDatabaseBackup() })
		a.button(x+544, y, min(150, w-554), 36, "Open backup folder", false, func() { call(syscall.NewLazyDLL("shell32.dll"), "ShellExecuteW", a.hwnd, W("open"), W(a.dir), 0, 0, 1) })
	} else {
		bw := (w - 10) / 2
		a.button(x, y, bw, 34, "Create snapshot now", true, func() { a.startDatabaseBackup("manual") })
		a.button(x+bw+10, y, bw, 34, "Verify newest", false, func() { a.verifyNewestDatabaseBackup() })
		y += 42
		a.button(x, y, bw, 34, "Restore newest", false, func() { a.restoreNewestDatabaseBackup() })
		a.button(x+bw+10, y, bw, 34, "Open backup folder", false, func() { call(syscall.NewLazyDLL("shell32.dll"), "ShellExecuteW", a.hwnd, W("open"), W(a.dir), 0, 0, 1) })
	}
	y += 46

	if policy.LastError != "" {
		a.panel(x, y, w, 45)
		a.text(x+10, y+5, w-20, 36, 10, false, p.amber, "Last backup issue: "+policy.LastError)
		y += 53
	}

	a.text(x, y, w-140, 25, 15, true, p.fg, fmt.Sprintf("Local database snapshots · %d found", len(a.backupCatalog)))
	a.button(x+w-130, y-2, 130, 28, "Refresh list", false, func() { a.refreshBackupCatalog(true) })
	y += 31
	if len(a.backupCatalog) == 0 {
		a.panel(x, y, w, 66)
		a.text(x+12, y+7, w-24, 52, 11, false, p.muted, "No managed SQLite snapshots found yet. Create one now or enable automatic backups. Encrypted .ibccbackup migration files are managed separately in Settings.")
		y += 74
	} else {
		for i, item := range a.backupCatalog {
			if i >= 12 || y+48 > a.h-44 {
				break
			}
			a.panel(x, y, w, 43)
			color := p.muted
			if item.Path == a.backupVerifiedPath {
				color = p.green
			}
			a.glyphCentered(x+7, y+5, 28, 31, 17, 0xE8A5, color)
			a.text(x+42, y+2, w-210, 18, 10, true, p.fg, item.Name)
			a.text(x+42, y+20, w-210, 18, 9, false, p.muted, item.Kind+" · "+item.Modified.Local().Format("2006-01-02 15:04 MST"))
			a.text(x+w-160, y+7, 148, 28, 10, true, color, formatBackupSize(item.SizeBytes))
			y += 49
		}
	}
	y += 6
	a.panel(x, y, w, 68)
	a.text(x+12, y+7, w-24, 55, 10, false, p.amber, "Important: automatic and database-only snapshots contain application state, not API keys or SSH private keys. For Windows reinstallation or migration, use the encrypted full migration backup in Settings and keep its passphrase separately. Automatic snapshots run only while Control Center is running (including minimized or in the system tray).")
	y += 78
	a.button(x, y, 150, 32, "Open Settings", false, func() { a.page = "Settings"; a.scroll = 0 })
	a.pageContentBottom = y + 40
}
