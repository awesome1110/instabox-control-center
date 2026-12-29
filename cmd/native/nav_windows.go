//go:build windows

package main

import (
	"instabox.local/controlcenter/internal/core"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Navigation model. The sidebar lists a handful of sections; every section
// groups related pages that are reached through a tab strip under the page
// title. Page names are the same identifiers the rest of the UI already uses
// (a.page = "VPS details", ...), so existing in-page links keep working.

type navTab struct{ page, label string }

type navSection struct {
	name  string
	glyph rune
	tabs  []navTab // first tab is the section's landing page
}

var navSections = []navSection{
	{"Overview", 0xE80F, []navTab{{"Overview", "Overview"}}},
	{"Machines", 0xE964, []navTab{
		{"VPS management", "All machines"},
		{"VPS details", "Details"},
		{"VPS metrics", "Metrics"},
		{"VPS organization", "Groups & tags"},
	}},
	{"Connect", 0xE756, []navTab{
		{"SSH connection center", "SSH"},
		{"Remote desktop", "Remote desktop"},
		{"File transfer", "Files"},
		{"SSH aliases", "Aliases"},
		{"SSH diagnostics", "Diagnostics"},
	}},
	{"Automation", 0xE787, []navTab{
		{"Automation center", "Schedules"},
		{"Automation history", "Schedule history"},
		{"Operation queue", "Operations"},
		{"Runtime & cooldown", "Cooldowns"},
		{"Activity history", "Activity"},
	}},
	{"Insights", 0xE9D2, []navTab{
		{"Fleet health", "Fleet health"},
		{"Fleet intelligence", "Intelligence"},
		{"Runtime reports", "Runtime"},
		{"Workspace usage", "Usage"},
	}},
	{"Settings", 0xE713, []navTab{
		{"Accounts", "Accounts"},
		{"Settings", "Preferences"},
		{"Backup manager", "Backups"},
		{"Diagnostics & updates", "Updates"},
	}},
}

// sectionFor returns the section that contains page and the page's tab label.
func sectionFor(page string) (*navSection, string) {
	for i := range navSections {
		for _, t := range navSections[i].tabs {
			if t.page == page {
				return &navSections[i], t.label
			}
		}
	}
	return &navSections[0], page
}

// navTabs draws the tab strip for the current page's section. It does nothing
// for single-page sections.
func (a *UI) navTabs(x, y, w int) {
	sec, _ := sectionFor(a.page)
	if len(sec.tabs) < 2 {
		return
	}
	p := a.palette
	const padX, charW, h = 14, 8, 30
	total := 0
	for _, t := range sec.tabs {
		total += utf8.RuneCountInString(t.label)*charW + 2*padX
	}
	pad := padX
	if total > w { // narrow window: tighten padding instead of overflowing
		pad = max(6, padX-(total-w)/(2*len(sec.tabs))-1)
	}
	a.box(x, y+h, w, 1, p.edge)
	cx := x
	for _, t := range sec.tabs {
		page, label := t.page, t.label
		tw := utf8.RuneCountInString(label)*charW + 2*pad
		active := a.page == page
		idx := len(a.focusables)
		if idx == a.keyboardFocus {
			a.roundBox(cx, y, tw, h, 6, p.bg, p.accent)
		}
		col := p.muted
		if active {
			col = p.fg
			a.box(cx+pad/2, y+h-2, tw-pad, 3, p.accent)
		}
		a.textCentered(cx, y, tw, h-2, 13, active, col, label)
		goTo := func() { a.page = page; a.scroll = 0; a.focus = "" }
		a.focusables = append(a.focusables, focusTarget{label: label, action: goTo})
		a.click(cx, y, tw, h, goTo)
		cx += tw
	}
}

// sentence turns an ALL-CAPS label ("RUNTIME TODAY") into sentence case
// ("Runtime today"). Mixed-case text is returned unchanged.
func sentence(s string) string {
	if s == "" || s != strings.ToUpper(s) || s == strings.ToLower(s) {
		return s
	}
	words := strings.Fields(strings.ToLower(s))
	for i, w := range words {
		if proper, ok := properNouns[strings.Trim(w, ".,:;/()·")]; ok {
			words[i] = strings.Replace(w, strings.Trim(w, ".,:;/()·"), proper, 1)
			continue
		}
		if acronyms[strings.Trim(w, ".,:;/()·")] {
			words[i] = strings.Replace(w, strings.Trim(w, ".,:;/()·"), strings.ToUpper(strings.Trim(w, ".,:;/()·")), 1)
		}
	}
	out := []rune(strings.Join(words, " "))
	out[0] = unicode.ToUpper(out[0])
	return string(out)
}

var acronyms = map[string]bool{
	"vps": true, "ssh": true, "cpu": true, "api": true, "ip": true, "ttl": true, "ca": true, "ui": true, "io": true, "vnc": true,
	"iana": true, "https": true, "http": true, "url": true, "csv": true, "json": true, "pem": true, "dns": true, "tcp": true, "sha": true, "hh:mm": true,
}

var properNouns = map[string]string{"windows": "Windows", "instabox": "InstaBox", "sqlite": "SQLite", "openssh": "OpenSSH", "ed25519": "Ed25519"}

// friendlyConfidence explains how trustworthy a machine's runtime figures are,
// in plain language instead of internal enum names.
func friendlyConfidence(code string) string {
	switch code {
	case "PROVIDER_EXACT":
		return "Exact runtime"
	case "OBSERVATION_BOUNDED":
		return "Estimated runtime"
	case "GAP_UNCERTAIN":
		return "Runtime has gaps"
	case "SIMULATED":
		return "Simulated"
	case "UNKNOWN":
		return "No runtime data yet"
	}
	return sentence(strings.ReplaceAll(code, "_", " "))
}

// friendlyStatus is the machine state as shown in tables: "Paused", "Paused · stale data",
// "Cooldown · 12m", "Reconnect required".
func friendlyStatus(m core.Machine) string {
	raw := displayMachineStatus(m)
	switch {
	case strings.HasPrefix(raw, "STALE / "):
		return sentence(strings.TrimPrefix(raw, "STALE / ")) + " · stale data"
	case strings.HasPrefix(raw, "COOLDOWN"):
		return "Cooldown" + strings.TrimPrefix(raw, "COOLDOWN")
	}
	return sentence(raw)
}

// pageDescription is the one-line explanation shown next to each page title.
var pageDescription = map[string]string{
	"Overview":              "Fleet status and the things that need attention",
	"VPS management":        "Every machine across your workspaces",
	"VPS details":           "Status, runtime and actions for one machine",
	"VPS metrics":           "Resource usage for one machine",
	"VPS organization":      "Group and tag machines to find them faster",
	"SSH connection center": "Check certificates and test real SSH handshakes",
	"Remote desktop":        "Open a browser-based desktop on a machine",
	"File transfer":         "Drag files to a machine, or pull files from it",
	"SSH aliases":           "Short names for ssh in PowerShell",
	"SSH diagnostics":       "Find out why an SSH connection fails",
	"Automation center":     "Pause and resume machines on a schedule",
	"Automation history":    "What your schedules did and what they missed",
	"Operation queue":       "Provider operations and what to do next",
	"Runtime & cooldown":    "Provider run limits and cooldown timers",
	"Activity history":      "Everything the app has done, newest first",
	"Fleet health":          "Machines that are stale, cooling down or need setup",
	"Fleet intelligence":    "Patterns and recommendations across the fleet",
	"Runtime reports":       "Tracked runtime per machine, exportable as CSV",
	"Workspace usage":       "Plan limits and usage per workspace",
	"Accounts":              "Connected InstaBox workspaces and API keys",
	"Settings":              "App behaviour, appearance and data",
	"Backup manager":        "Encrypted backups and restores",
	"Diagnostics & updates": "Local checks and application updates",
}
