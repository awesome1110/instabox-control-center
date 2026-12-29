package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"instabox.local/controlcenter/internal/core"
	"instabox.local/controlcenter/internal/sshconfig"
	"instabox.local/controlcenter/internal/sshdiag"
)

func sshReadiness(m core.Machine, now time.Time) (string, string, int) {
	if strings.TrimSpace(m.SSHAlias) == "" {
		return "SETUP NEEDED", "No local OpenSSH alias is configured.", 0
	}
	if strings.TrimSpace(m.SSHPrivateKeyPath) == "" {
		return "KEY NOT TRACKED", "The account-specific private-key path is not recorded.", 1
	}
	if _, err := os.Stat(m.SSHPrivateKeyPath); err != nil {
		return "KEY FILE MISSING", "The tracked private-key file cannot be found.", 2
	}
	if strings.TrimSpace(m.SSHCertificatePath) == "" {
		return "CERTIFICATE MISSING", "The provider-issued certificate path is not recorded.", 2
	}
	if _, err := os.Stat(m.SSHCertificatePath); err != nil && !strings.EqualFold(m.State, "RUNNING") && m.SSHCertificateExpiresAt.IsZero() {
		return "CERT ON NEXT RUN", "The alias is ready. Its certificate is issued automatically the next time this machine is running.", 5
	}
	if _, err := os.Stat(m.SSHCertificatePath); err != nil {
		return "CERTIFICATE MISSING", "The provider-issued certificate file cannot be found.", 2
	}
	if m.SSHCertificateExpiresAt.IsZero() {
		return "EXPIRY UNKNOWN", "The local certificate exists, but its provider expiry is unknown.", 2
	}
	if !m.SSHCertificateExpiresAt.After(now) {
		return "CERTIFICATE EXPIRED", "Refresh the provider-issued certificate before connecting.", 3
	}
	if m.SSHCertificateExpiresAt.Sub(now) <= core.SSHCertificateWarningWindow {
		return "EXPIRING SOON", "Certificate expires " + m.SSHCertificateExpiresAt.Local().Format("2006-01-02 15:04 MST"), 2
	}
	return "CONFIGURED", "Certificate tracked until " + m.SSHCertificateExpiresAt.Local().Format("2006-01-02 15:04 MST"), 4
}

func sshReadinessColor(status string, p pal) uint32 {
	switch status {
	case "SETUP NEEDED", "KEY NOT TRACKED", "EXPIRING SOON", "EXPIRY UNKNOWN", "CERT ON NEXT RUN":
		return p.amber
	case "KEY FILE MISSING", "CERTIFICATE MISSING", "CERTIFICATE EXPIRED":
		return p.red
	default:
		return p.green
	}
}

func (a *UI) startSSHDiagnostics(m core.Machine) {
	if strings.TrimSpace(m.SSHAlias) == "" {
		a.notice = "This VPS has no SSH alias. Configure one in SSH aliases first."
		return
	}
	if a.sshDiagnosticBusy {
		return
	}
	a.sshDiagnosticBusy = true
	alias, config := m.SSHAlias, a.sshConfigPath
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		report := sshdiag.Run(ctx, alias, config)
		b, _ := json.Marshal(report)
		select {
		case a.uiMsg <- "SSH_DIAG|" + string(b):
		default:
		}
	}()
}

func (a *UI) startSSHConnectionTest(m core.Machine) {
	if strings.TrimSpace(m.SSHAlias) == "" {
		a.notice = "This VPS has no SSH alias. Configure one before testing a connection."
		return
	}
	if a.sshConnectionBusy {
		return
	}
	a.sshConnectionResult = nil
	a.sshConnectionBusy = true
	a.sshConnectionMachine = m.ID
	alias, config, machineID := m.SSHAlias, a.sshConfigPath, m.ID
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		result := sshdiag.TestConnection(ctx, alias, config)
		b, _ := json.Marshal(result)
		select {
		case a.uiMsg <- "SSH_CONNECT|" + machineID + "|" + string(b):
		default:
		}
	}()
	a.notice = "Testing one non-interactive SSH handshake. No VPS lifecycle action or remote command will be sent."
}

func (a *UI) sshConnectionCenter(s core.State, x, y, w int) {
	p := a.palette
	now := time.Now()
	if a.sshCenterFilter == "" {
		a.sshCenterFilter = "ALL"
	}
	machines := make([]core.Machine, 0, len(s.Machines))
	configured, setupNeeded, credentialAttention, certConfigured := 0, 0, 0, 0
	for _, m := range s.Machines {
		if m.Demo {
			continue
		}
		status, _, rank := sshReadiness(m, now)
		if status == "SETUP NEEDED" {
			setupNeeded++
		} else {
			configured++
		}
		if rank >= 1 && rank <= 3 {
			credentialAttention++
		}
		if rank == 4 {
			certConfigured++
		}
		if !strings.Contains(strings.ToLower(m.Name+" "+m.SSHAlias+" "+core.AccountName(s, m.Account)), strings.ToLower(strings.TrimSpace(a.sshQuery))) && strings.TrimSpace(a.sshQuery) != "" {
			continue
		}
		if a.sshCenterFilter == "CONFIGURED" && m.SSHAlias == "" {
			continue
		}
		if a.sshCenterFilter == "NEEDS SETUP" && m.SSHAlias != "" {
			continue
		}
		if a.sshCenterFilter == "CERT ATTENTION" && (rank < 1 || rank > 3) {
			continue
		}
		if a.sshCenterFilter == "VALID" && rank != 4 {
			continue
		}
		machines = append(machines, m)
	}
	priority := func(m core.Machine) int {
		_, _, rank := sshReadiness(m, now)
		return rank
	}
	sort.SliceStable(machines, func(i, j int) bool {
		pi, pj := priority(machines[i]), priority(machines[j])
		if pi != pj {
			return pi < pj
		}
		return strings.ToLower(machines[i].Name) < strings.ToLower(machines[j].Name)
	})

	a.text(x, y, w, 24, 12, false, p.muted, "Check certificate readiness and verify a real SSH handshake. New certificates are requested for 24 hours.")
	y += 34

	cardCols := 4
	if w < 900 {
		cardCols = 2
	}
	if w < 480 {
		cardCols = 1
	}
	gap := 10
	cw := (w - gap*(cardCols-1)) / cardCols
	cards := []struct {
		label, value string
		glyph        rune
		color        uint32
		filter       string
	}{
		{"CONFIGURED ALIASES", fmt.Sprint(configured), 0xE756, p.accent, "CONFIGURED"},
		{"NEEDS SETUP", fmt.Sprint(setupNeeded), 0xE7BA, p.amber, "NEEDS SETUP"},
		{"CREDENTIAL ISSUES", fmt.Sprint(credentialAttention), 0xE7BA, p.red, "CERT ATTENTION"},
		{"CERTS VALID >2H", fmt.Sprint(certConfigured), 0xE73E, p.green, "VALID"},
	}
	for i, card := range cards {
		card := card
		a.dashboardMetricCard(x+(i%cardCols)*(cw+gap), y+(i/cardCols)*82, cw, 70, card.label, card.value, card.glyph, card.color, func() {
			a.sshCenterFilter = card.filter
			a.sshCenterOffset = 0
			a.scroll = 0
		})
	}
	y += ((len(cards) + cardCols - 1) / cardCols) * 82

	filterLabels := []string{"ALL", "CONFIGURED", "NEEDS SETUP", "CERT ATTENTION", "VALID"}
	filterBelow := w < 850
	searchW := min(480, w/2)
	if filterBelow {
		a.input(x, y, w, "SEARCH VPS / ALIAS / WORKSPACE", a.sshQuery, "sshSearch")
		filterY := y + 68
		filterW := (w - 24) / len(filterLabels)
		filterX := x
		for _, label := range filterLabels {
			label := label
			buttonLabel := label
			if label == "CERT ATTENTION" {
				buttonLabel = "CERTS"
			}
			if w < 600 {
				switch label {
				case "CONFIGURED":
					buttonLabel = "ALIASES"
				case "NEEDS SETUP":
					buttonLabel = "SETUP"
				case "VALID":
					buttonLabel = "VALID"
				}
			}
			a.button(filterX, filterY, filterW-5, 32, buttonLabel, a.sshCenterFilter == label, func() {
				a.sshCenterFilter = label
				a.sshCenterOffset = 0
				a.scroll = 0
			})
			filterX += filterW
		}
		y += 112
	} else {
		a.input(x, y, searchW, "SEARCH VPS / ALIAS / WORKSPACE", a.sshQuery, "sshSearch")
		filterY := y + 26
		filterW := (w - searchW - 16) / len(filterLabels)
		filterX := x + searchW + 12
		for _, label := range filterLabels {
			label := label
			buttonLabel := label
			if label == "CERT ATTENTION" {
				buttonLabel = "CERTS"
			}
			if w < 1050 {
				switch label {
				case "CONFIGURED":
					buttonLabel = "ALIASES"
				case "NEEDS SETUP":
					buttonLabel = "SETUP"
				case "VALID":
					buttonLabel = "VALID"
				}
			}
			a.button(filterX, filterY, filterW-4, 32, buttonLabel, a.sshCenterFilter == label, func() {
				a.sshCenterFilter = label
				a.sshCenterOffset = 0
				a.scroll = 0
			})
			filterX += filterW
		}
		y += 76
	}

	listH := min(260, max(100, a.h-y-405))
	a.panel(x, y, w, listH)
	if len(machines) == 0 {
		a.text(x+14, y+8, w-28, listH-16, 12, false, p.muted, "No VPS matches this SSH filter. Clear the search or choose All to see the complete provider-backed inventory.")
	} else {
		rowsAvailable := max(1, (listH-10)/38)
		start := a.listScrollIn(x, w, y, listH, len(machines), 38)
		end := min(len(machines), start+rowsAvailable)
		rowY := y + 6
		for _, m := range machines[start:end] {
			m := m
			selected := m.ID == a.selected
			if selected {
				a.roundBox(x+7, rowY, w-14, 35, 6, p.selected, p.selected)
			}
			status, _, _ := sshReadiness(m, now)
			statusColor := sshReadinessColor(status, p)
			nameW := max(120, w/4-20)
			aliasW := max(110, w/4-20)
			a.glyphCentered(x+10, rowY, 27, 35, 16, 0xE964, p.accent)
			a.text(x+43, rowY, nameW, 35, 11, true, p.fg, m.Name)
			alias := "No alias"
			if m.SSHAlias != "" {
				alias = "ssh " + m.SSHAlias
			}
			a.text(x+w/4, rowY, aliasW, 35, 10, false, p.muted, alias)
			a.text(x+w/2, rowY, w/4-10, 35, 10, false, p.muted, core.AccountName(s, m.Account))
			a.text(x+w*3/4, rowY, w/4-22, 35, 10, true, statusColor, status)
			a.click(x+7, rowY, w-14, 35, func() {
				a.selected = m.ID
				a.selectedGroup = m.GroupID
				a.organizationTags = strings.Join(m.Tags, ", ")
				if m.SSHAlias != "" {
					a.sshAlias = m.SSHAlias
				} else {
					a.sshAlias = sshconfig.SuggestAlias(m.Name)
				}
			})
			rowY += 38
		}
	}
	y += listH + 12

	var m core.Machine
	selectedOK := false
	if a.selected != "" {
		m, selectedOK = core.Find(s, a.selected)
		selectedOK = selectedOK && !m.Demo
		if selectedOK {
			foundInFilter := false
			for _, visible := range machines {
				if visible.ID == m.ID {
					foundInFilter = true
					break
				}
			}
			selectedOK = foundInFilter
		}
	}
	if !selectedOK && len(machines) > 0 {
		m, selectedOK = machines[0], true
		a.selected = m.ID
		if m.SSHAlias != "" {
			a.sshAlias = m.SSHAlias
		} else {
			a.sshAlias = sshconfig.SuggestAlias(m.Name)
		}
	}
	if !selectedOK {
		a.panel(x, y, w, 78)
		a.text(x+14, y+8, w-28, 24, 14, true, p.fg, "No real VPS inventory available")
		a.text(x+14, y+34, w-28, 34, 11, false, p.muted, "Connect an InstaBox workspace and synchronize its provider-backed inventory before configuring SSH.")
		y += 88
		a.pageContentBottom = y
		return
	}

	status, detail, _ := sshReadiness(m, now)
	statusColor := sshReadinessColor(status, p)
	alias := "Not configured"
	if m.SSHAlias != "" {
		alias = "ssh " + m.SSHAlias
	}
	host := m.SSHHost
	if host == "" {
		host = "Not issued by provider yet"
	} else if m.SSHPort > 0 {
		host = fmt.Sprintf("%s:%d", host, m.SSHPort)
	}
	if w < 680 {
		a.panel(x, y, w, 154)
		a.text(x+14, y+7, w-220, 24, 14, true, p.fg, m.Name+" · "+core.AccountName(s, m.Account))
		a.statusPill(x+w-190, y+7, 176, 25, status, statusColor)
		a.text(x+14, y+36, w-28, 19, 10, true, p.muted, "LOCAL ALIAS · "+alias)
		a.text(x+14, y+58, w-28, 19, 10, true, p.fg, "GATEWAY · "+host)
		a.text(x+14, y+82, w-28, 60, 10, false, p.muted, "CERTIFICATE · "+detail)
		y += 164
	} else {
		a.panel(x, y, w, 104)
		a.text(x+14, y+7, w-220, 24, 15, true, p.fg, m.Name+" · "+core.AccountName(s, m.Account))
		a.statusPill(x+w-190, y+7, 176, 25, status, statusColor)
		a.text(x+14, y+37, w/3-20, 22, 10, true, p.muted, "LOCAL ALIAS")
		a.text(x+14, y+57, w/3-20, 30, 12, true, p.accent, alias)
		a.text(x+w/3, y+37, w/3-18, 22, 10, true, p.muted, "GATEWAY")
		a.text(x+w/3, y+57, w/3-18, 30, 11, false, p.fg, host)
		a.text(x+w*2/3, y+37, w/3-24, 22, 10, true, p.muted, "CERTIFICATE")
		a.text(x+w*2/3, y+57, w/3-24, 30, 10, false, p.fg, detail)
		y += 114
	}

	type action struct {
		label   string
		primary bool
		run     func()
	}
	testLabel := "Test SSH handshake"
	if a.sshConnectionBusy && a.sshConnectionMachine == m.ID {
		testLabel = "Testing handshake…"
	}
	refreshLabel := "Refresh certificate"
	if a.sshBusy {
		refreshLabel = "Refreshing certificate…"
	}
	actions := []action{
		{testLabel, true, func() { a.startSSHConnectionTest(m) }},
		{"Run diagnostics", false, func() { a.startSSHDiagnostics(m) }},
		{refreshLabel, false, func() {
			if m.SSHAlias == "" || m.SSHPrivateKeyPath == "" {
				a.page = "SSH aliases"
				a.scroll = 0
				a.notice = "Generate the SSH alias and account-specific key pair before refreshing its certificate."
				return
			}
			if a.sshBusy {
				return
			}
			a.sshConnectionResult = nil
			a.sshBusy = true
			mid := m.ID
			go func() {
				err := a.e.RefreshSSHCertificate(mid)
				message := "SSH certificate refreshed for " + m.Name + "."
				if err != nil {
					message = "SSH certificate refresh failed: " + err.Error()
				}
				select {
				case a.uiMsg <- message:
				default:
				}
			}()
		}},
		{"Open terminal", false, func() {
			if err := a.openSSHExecutable(m.SSHAlias); err != nil {
				a.notice = err.Error()
			} else {
				a.notice = "Opened one SSH terminal for " + m.SSHAlias + "."
			}
		}},
		{"Manage alias", false, func() {
			a.page = "SSH aliases"
			a.scroll = 0
		}},
	}
	cols := 5
	if w < 1050 {
		cols = 3
	}
	if w < 560 {
		cols = 2
	}
	buttonGap := 8
	buttonW := (w - buttonGap*(cols-1)) / cols
	for i, item := range actions {
		item := item
		a.button(x+(i%cols)*(buttonW+buttonGap), y+(i/cols)*40, buttonW, 33, item.label, item.primary, item.run)
	}
	y += ((len(actions)+cols-1)/cols)*40 + 8

	if a.sshConnectionResult != nil && a.sshConnectionMachine == m.ID && a.sshConnectionResult.Alias == m.SSHAlias {
		result := a.sshConnectionResult
		color, label := p.red, "HANDSHAKE FAILED"
		if result.Success {
			color, label = p.green, "HANDSHAKE VERIFIED"
		}
		a.panel(x, y, w, 68)
		a.statusPill(x+10, y+8, 174, 25, label, color)
		a.text(x+196, y+4, w-208, 27, 11, true, color, result.Message)
		a.text(x+196, y+32, w-208, 25, 10, false, p.muted, fmt.Sprintf("Checked %s · Duration %s · Alias %s", result.CheckedAt.Local().Format("2006-01-02 15:04:05"), core.Duration(result.Duration), result.Alias))
		y += 78
	} else if a.sshConnectionBusy && a.sshConnectionMachine == m.ID {
		a.panel(x, y, w, 48)
		a.text(x+12, y, w-24, 48, 11, false, p.accent, "Testing SSH authentication and gateway handshake. The test uses BatchMode, no PTY, no remote command and one connection attempt.")
		y += 58
	}
	if a.sshDiagnosticReport != nil && a.sshDiagnosticReport.Alias == m.SSHAlias {
		pass, warn, fail := 0, 0, 0
		for _, check := range a.sshDiagnosticReport.Checks {
			switch check.Status {
			case "PASS":
				pass++
			case "WARN":
				warn++
			case "FAIL":
				fail++
			}
		}
		a.panel(x, y, w, 48)
		lineColor := p.green
		if fail > 0 {
			lineColor = p.red
		} else if warn > 0 {
			lineColor = p.amber
		}
		a.text(x+12, y, w-24, 48, 11, true, lineColor, fmt.Sprintf("Latest local diagnostics · %d passed · %d warnings · %d failed · %s", pass, warn, fail, a.sshDiagnosticReport.GeneratedAt.Local().Format("15:04:05")))
		y += 58
	}
	a.panel(x, y, w, 54)
	a.note(x+12, y+5, w-24, 44, 10, false, p.muted, "Handshake testing verifies actual SSH authentication and host-key acceptance. It sends no remote command and does not change VPS lifecycle state. A successful test does not guarantee that every application-specific remote workflow will work.")
	y += 64
	a.pageContentBottom = y
}
