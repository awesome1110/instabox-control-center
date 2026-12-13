package main

import (
	"encoding/json"
	"fmt"
	"instabox.local/controlcenter/internal/core"
	"instabox.local/controlcenter/internal/portable"
	"instabox.local/controlcenter/internal/sshconfig"
	"instabox.local/controlcenter/internal/sshdiag"
	"instabox.local/controlcenter/internal/startup"
	"instabox.local/controlcenter/internal/update"
	"instabox.local/controlcenter/internal/winstore"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

var u = syscall.NewLazyDLL("user32.dll")
var g = syscall.NewLazyDLL("gdi32.dll")
var k = syscall.NewLazyDLL("kernel32.dll")

func call(d *syscall.LazyDLL, n string, a ...any) uintptr {
	proc := d.NewProc(n)
	args := make([]uintptr, len(a))
	for i, v := range a {
		switch t := v.(type) {
		case uintptr:
			args[i] = t
		case int:
			args[i] = uintptr(t)
		case uint32:
			args[i] = uintptr(t)
		case unsafe.Pointer:
			args[i] = uintptr(t)
		case *uint16:
			args[i] = uintptr(unsafe.Pointer(t))
		default:
			panic("unsupported Win32 argument")
		}
	}
	r, _, _ := proc.Call(args...)
	runtime.KeepAlive(a)
	return r
}
func wide(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", ""))
	return p
}
func P(p unsafe.Pointer) unsafe.Pointer { return p }
func W(s string) *uint16                { return wide(s) }

type rect struct{ L, T, R, B int32 }
type point struct{ X, Y int32 }
type msg struct {
	H       uintptr
	M       uint32
	W, L    uintptr
	Time    uint32
	Pt      point
	Private uint32
}
type wc struct {
	Size, Style                                                uint32
	Proc                                                       uintptr
	ClsExtra, WndExtra                                         int32
	Instance, Icon, Cursor, Background, Menu, Class, IconSmall uintptr
}
type paint struct {
	DC              uintptr
	Erase           int32
	R               rect
	Restore, Update int32
	Reserved        [32]byte
}
type hit struct {
	r rect
	f func()
}
type focusTarget struct {
	label  string
	focus  string
	action func()
}
type notifyIconData struct {
	CbSize           uint32
	HWnd             uintptr
	UID              uint32
	Flags            uint32
	CallbackMessage  uint32
	Icon             uintptr
	Tip              [128]uint16
	State            uint32
	StateMask        uint32
	Info             [256]uint16
	TimeoutOrVersion uint32
	InfoTitle        [64]uint16
	InfoFlags        uint32
	Guid             [16]byte
	BalloonIcon      uintptr
}
type iconInfo struct {
	FIcon, XHotspot, YHotspot uint32
	HbmMask, HbmColor         uintptr
}
type highContrastInfo struct {
	Size          uint32
	Flags         uint32
	DefaultScheme *uint16
}
type openFileName struct {
	StructSize                 uint32
	Owner, Instance            uintptr
	Filter, CustomFilter       *uint16
	MaxCustFilter, FilterIndex uint32
	File                       *uint16
	MaxFile                    uint32
	FileTitle                  *uint16
	MaxFileTitle               uint32
	InitialDir, Title          *uint16
	Flags                      uint32
	FileOffset, FileExtension  uint16
	DefExt                     *uint16
	CustData                   uintptr
	Hook                       uintptr
	TemplateName               *uint16
	Reserved                   uintptr
	Reserved2                  uint32
	FlagsEx                    uint32
}
type UI struct {
	e                                                                                     *core.Engine
	dir                                                                                   string
	hwnd                                                                                  uintptr
	page, filter, query, selected, name, key, focus, notice                               string
	newGroupName, organizationTags, savedViewName                                         string
	selectedGroup, activeSavedView, updateManifestURL, updateStatus                       string
	viewTag                                                                               string
	viewFavoritesOnly, viewCooldownOnly, viewStaleOnly, viewPendingOnly, viewSSHReadyOnly bool
	quietStart, quietEnd, quietZone, cooldownWarningMinutes                               string
	backupPassphrase, backupPassphraseConfirm                                             string
	sshAlias, sshQuery, sshConfigPath                                                     string
	scheduleTime, scheduleZone, scheduleDays                                              string
	metricsRaw, metricsError, metricsMachine                                              string
	usageRaw, usageError, usageAccount                                                    string
	usageBusy                                                                             bool
	usageLoadedAt                                                                         time.Time
	metricsBusy                                                                           bool
	metricsSince                                                                          time.Duration
	selectedAccount                                                                       string
	replaceKey                                                                            bool
	live, connecting, liveActionsEnabled                                                  bool
	selectedIDs                                                                           map[string]bool
	sortByRuntime                                                                         bool
	trayAdded, exitRequested, startHidden, notificationsEnabled                           bool
	startAtLogin, startMinimizedAtLogin                                                   bool
	lastOpStates                                                                          map[string]string
	scroll                                                                                int
	hits                                                                                  []hit
	palette                                                                               pal
	fonts                                                                                 map[string]uintptr
	uiMsg                                                                                 chan string
	sshDiagnosticReport                                                                   *sshdiag.Report
	sshDiagnosticBusy, updateBusy                                                         bool
	updateResult                                                                          *update.Result
	lastAccountHealth                                                                     map[string]string
	focusables                                                                            []focusTarget
	keyboardFocus, navScroll                                                              int
	highContrast                                                                          bool
	dc                                                                                    uintptr
	appIcon                                                                               uintptr
	cooldownSSHBusy                                                                       map[string]bool
	sshBusy                                                                               bool
	w, h                                                                                  int // logical 96-DPI units
	dpi                                                                                   uint32
	scale, userScale                                                                      float64
	confirm                                                                               string
	confirmFn                                                                             func()
}

var ui *UI

func rgb(v uint32) uintptr { return uintptr((v&255)<<16 | v&0xff00 | (v>>16)&255) }

type pal struct{ bg, side, panel, edge, fg, muted, accent, green, amber, red, selected uint32 }

func palette(light, highContrast bool) pal {
	if highContrast {
		return pal{0x000000, 0x000000, 0x000000, 0xFFFFFF, 0xFFFFFF, 0xE0E0E0, 0x00FFFF, 0x00FF00, 0xFFFF00, 0xFF6060, 0x333333}
	}
	if light {
		return pal{0xF3F5FA, 0xFFFFFF, 0xFFFFFF, 0xDCE2EB, 0x18243A, 0x53647C, 0x4F5BCE, 0x087E65, 0x9A5900, 0xB52F42, 0xE5E9FF}
	}
	return pal{0x101520, 0x151D2B, 0x1B2434, 0x303D52, 0xEDF2FA, 0x9CAAC0, 0x9AA7FF, 0x4BD5AD, 0xF2BC66, 0xF68B99, 0x303B5C}
}

func readHighContrast() bool {
	info := highContrastInfo{Size: uint32(unsafe.Sizeof(highContrastInfo{}))}
	if call(u, "SystemParametersInfoW", 0x0042, uintptr(info.Size), P(unsafe.Pointer(&info)), 0) == 0 {
		return false
	}
	return info.Flags&0x00000001 != 0
}
func main() {
	runtime.LockOSThread()
	s, err := winstore.Open()
	if err != nil {
		alert(0, err.Error())
		return
	}
	e, err := core.New(s)
	if err != nil {
		s.Close()
		alert(0, err.Error())
		return
	}
	defer e.Close()
	// Live lifecycle controls are enabled for every interactive session by user request.
	// This only authorizes explicitly initiated actions and configured schedules; it does
	// not replay interrupted operations or issue arbitrary lifecycle requests at startup.
	e.SetLiveWritesEnabled(true)
	startHidden := false
	for _, arg := range os.Args[1:] {
		if arg == "--tray" {
			startHidden = true
		}
	}
	ui = &UI{e: e, dir: s.Dir, page: "Overview", filter: "ALL", fonts: map[string]uintptr{}, uiMsg: make(chan string, 32), live: true, liveActionsEnabled: true, selectedIDs: map[string]bool{}, startHidden: startHidden, notificationsEnabled: true, lastOpStates: map[string]string{}, cooldownSSHBusy: map[string]bool{}, lastAccountHealth: map[string]string{}, userScale: 1.0, dpi: 96, scale: 1.0, sshConfigPath: sshconfig.DefaultConfigPath(), scheduleTime: "09:00", scheduleZone: "Local", scheduleDays: "MON,WED,FRI", metricsSince: 15 * time.Minute, highContrast: readHighContrast(), keyboardFocus: -1}
	ui.loadUIScale()
	ui.loadNotificationSetting()
	ui.loadStartupSetting()
	if err = ui.run(); err != nil {
		alert(0, err.Error())
	}
	for _, f := range ui.fonts {
		call(g, "DeleteObject", f)
	}
}
func alert(h uintptr, s string) { call(u, "MessageBoxW", h, W(s), W("InstaBox Control Center"), 0x10) }

func chooseSQLiteFile(owner uintptr, initialDir string) string {
	filter := utf16.Encode([]rune("SQLite backup (*.sqlite3;*.db)\x00*.sqlite3;*.db\x00All files\x00*.*\x00\x00"))
	file := make([]uint16, 32768)
	title, _ := syscall.UTF16PtrFromString("Select InstaBox Control Center backup")
	initial, _ := syscall.UTF16PtrFromString(initialDir)
	of := openFileName{StructSize: uint32(unsafe.Sizeof(openFileName{})), Owner: owner, Filter: &filter[0], FilterIndex: 1, File: &file[0], MaxFile: uint32(len(file)), InitialDir: initial, Title: title, Flags: 0x1000 | 0x800 | 0x8}
	proc := syscall.NewLazyDLL("comdlg32.dll").NewProc("GetOpenFileNameW")
	ok, _, _ := proc.Call(uintptr(unsafe.Pointer(&of)))
	runtime.KeepAlive(filter)
	runtime.KeepAlive(file)
	runtime.KeepAlive(title)
	runtime.KeepAlive(initial)
	runtime.KeepAlive(of)
	if ok == 0 {
		return ""
	}
	return syscall.UTF16ToString(file)
}

func chooseExecutableFile(owner uintptr, initialDir string) string {
	filter := utf16.Encode([]rune("Windows executable (*.exe)\x00*.exe\x00All files\x00*.*\x00\x00"))
	file := make([]uint16, 32768)
	title, _ := syscall.UTF16PtrFromString("Select downloaded InstaBox Control Center executable")
	initial, _ := syscall.UTF16PtrFromString(initialDir)
	of := openFileName{StructSize: uint32(unsafe.Sizeof(openFileName{})), Owner: owner, Filter: &filter[0], FilterIndex: 1, File: &file[0], MaxFile: uint32(len(file)), InitialDir: initial, Title: title, Flags: 0x1000 | 0x800 | 0x8}
	proc := syscall.NewLazyDLL("comdlg32.dll").NewProc("GetOpenFileNameW")
	ok, _, _ := proc.Call(uintptr(unsafe.Pointer(&of)))
	runtime.KeepAlive(filter)
	runtime.KeepAlive(file)
	runtime.KeepAlive(title)
	runtime.KeepAlive(initial)
	runtime.KeepAlive(of)
	if ok == 0 {
		return ""
	}
	return syscall.UTF16ToString(file)
}

func choosePortableBackupFile(owner uintptr, initialDir string, save bool) string {
	filter := utf16.Encode([]rune("InstaBox encrypted migration backup (*.ibccbackup)\x00*.ibccbackup\x00All files\x00*.*\x00\x00"))
	file := make([]uint16, 32768)
	titleText := "Select encrypted InstaBox migration backup"
	if save {
		titleText = "Save encrypted InstaBox migration backup"
	}
	title, _ := syscall.UTF16PtrFromString(titleText)
	initial, _ := syscall.UTF16PtrFromString(initialDir)
	ext, _ := syscall.UTF16PtrFromString("ibccbackup")
	flags := uint32(0x80000 | 0x800) // explorer + path must exist
	if save {
		flags |= 0x2
	} else {
		flags |= 0x1000 | 0x8
	} // overwrite prompt OR file must exist + read-only check
	of := openFileName{StructSize: uint32(unsafe.Sizeof(openFileName{})), Owner: owner, Filter: &filter[0], FilterIndex: 1, File: &file[0], MaxFile: uint32(len(file)), InitialDir: initial, Title: title, Flags: flags, DefExt: ext}
	procName := "GetOpenFileNameW"
	if save {
		procName = "GetSaveFileNameW"
	}
	proc := syscall.NewLazyDLL("comdlg32.dll").NewProc(procName)
	ok, _, _ := proc.Call(uintptr(unsafe.Pointer(&of)))
	runtime.KeepAlive(filter)
	runtime.KeepAlive(file)
	runtime.KeepAlive(title)
	runtime.KeepAlive(initial)
	runtime.KeepAlive(ext)
	runtime.KeepAlive(of)
	if ok == 0 {
		return ""
	}
	path := syscall.UTF16ToString(file)
	if save && !strings.HasSuffix(strings.ToLower(path), ".ibccbackup") {
		path += ".ibccbackup"
	}
	return path
}

func (a *UI) tray(action uint32, title, message string) bool {
	d := notifyIconData{CbSize: uint32(unsafe.Sizeof(notifyIconData{})), HWnd: a.hwnd, UID: 1}
	switch action {
	case 0: // NIM_ADD
		d.Flags = 1 | 2 | 4
		d.CallbackMessage = 0x8001
		d.Icon = a.appIcon
		if d.Icon == 0 {
			d.Icon = call(u, "LoadIconW", 0, 32512)
		}
		copy(d.Tip[:], syscall.StringToUTF16("InstaBox Control Center"))
	case 2: // NIM_DELETE
		d.Flags = 0
	default: // NIM_MODIFY balloon
		d.Flags = 16
		copy(d.InfoTitle[:], syscall.StringToUTF16(title))
		copy(d.Info[:], syscall.StringToUTF16(message))
		d.InfoFlags = 1
	}
	shell := syscall.NewLazyDLL("shell32.dll")
	ok, _, _ := shell.NewProc("Shell_NotifyIconW").Call(uintptr(action), uintptr(unsafe.Pointer(&d)))
	return ok != 0
}
func (a *UI) notify(title, message string) {
	if a.trayAdded && a.notificationsEnabled {
		a.tray(1, title, message)
	}
}
func (a *UI) showTrayMenu() {
	menu := call(u, "CreatePopupMenu")
	if menu == 0 {
		return
	}
	call(u, "AppendMenuW", menu, 0, 1, W("Open Control Center"))
	call(u, "AppendMenuW", menu, 0x800, 0, 0)
	call(u, "AppendMenuW", menu, 0, 2, W("Exit and stop monitoring"))
	var pt point
	call(u, "GetCursorPos", P(unsafe.Pointer(&pt)))
	call(u, "SetForegroundWindow", a.hwnd)
	cmd := call(u, "TrackPopupMenu", menu, 0x0100|0x0002, uintptr(pt.X), uintptr(pt.Y), 0, a.hwnd, 0)
	call(u, "DestroyMenu", menu)
	call(u, "PostMessageW", a.hwnd, 0, 0, 0)
	if cmd == 1 {
		call(u, "ShowWindow", a.hwnd, 5)
		call(u, "SetForegroundWindow", a.hwnd)
		invalidate(a.hwnd)
	}
	if cmd == 2 {
		a.exitRequested = true
		call(u, "DestroyWindow", a.hwnd)
	}
}
func (a *UI) run() error {
	// Per-monitor-v2 awareness lets Windows notify us when the window moves
	// between monitors with different scaling factors. Fall back to system
	// DPI awareness only on older Windows builds.
	if call(u, "SetProcessDpiAwarenessContext", uintptr(^uintptr(3))) == 0 {
		call(u, "SetProcessDPIAware")
	}
	dpi := uint32(call(u, "GetDpiForSystem"))
	if dpi == 0 {
		dpi = 96
	}
	a.dpi = dpi
	a.updateScale()
	a.appIcon = a.makeAppIcon()
	inst := call(k, "GetModuleHandleW", 0)
	class := wide("InstaBoxGoPreviewWindow")
	c := wc{Size: uint32(unsafe.Sizeof(wc{})), Style: 3, Proc: syscall.NewCallback(wnd), Instance: inst, Icon: a.appIcon, IconSmall: a.appIcon, Cursor: call(u, "LoadCursorW", 0, 32512), Class: uintptr(unsafe.Pointer(class))}
	if call(u, "RegisterClassExW", P(unsafe.Pointer(&c))) == 0 {
		return fmt.Errorf("window class registration failed")
	}
	// Size the initial window for the current monitor. At high Windows display
	// scaling percentages the physical window is capped to the available screen.
	screenW := int(call(u, "GetSystemMetrics", 0))
	screenH := int(call(u, "GetSystemMetrics", 1))
	windowW, windowH := a.px(1220), a.px(820)
	if screenW > 0 && windowW > screenW*92/100 {
		windowW = screenW * 92 / 100
	}
	if screenH > 0 && windowH > screenH*88/100 {
		windowH = screenH * 88 / 100
	}
	h := call(u, "CreateWindowExW", 0, P(unsafe.Pointer(class)), W("InstaBox Control Center | Go "+core.Version), 0x10CF0000, 0x80000000, 0x80000000, windowW, windowH, 0, 0, inst, 0)
	if h == 0 {
		return fmt.Errorf("window creation failed")
	}
	a.hwnd = h
	if a.appIcon != 0 {
		call(u, "SendMessageW", h, 0x80, 1, a.appIcon)
		call(u, "SendMessageW", h, 0x80, 0, a.appIcon)
	}
	if windowDPI := uint32(call(u, "GetDpiForWindow", h)); windowDPI != 0 && windowDPI != a.dpi {
		a.dpi = windowDPI
		a.updateScale()
	}
	a.trayAdded = a.tray(0, "", "")
	if a.startHidden && a.trayAdded {
		call(u, "ShowWindow", h, 0)
	} else {
		call(u, "ShowWindow", h, 5)
	}
	call(u, "UpdateWindow", h)
	call(u, "SetTimer", h, 1, 1000, 0)
	var m msg
	for {
		r := int32(call(u, "GetMessageW", P(unsafe.Pointer(&m)), 0, 0, 0))
		if r <= 0 {
			break
		}
		call(u, "TranslateMessage", P(unsafe.Pointer(&m)))
		call(u, "DispatchMessageW", P(unsafe.Pointer(&m)))
	}
	return nil
}
func invalidate(h uintptr) { call(u, "InvalidateRect", h, 0, 0) }
func wnd(h uintptr, m uint32, w, l uintptr) uintptr {
	a := ui
	switch m {
	case 0x02E0: // WM_DPICHANGED
		newDPI := uint32(w & 0xffff)
		if newDPI == 0 {
			newDPI = 96
		}
		a.dpi = newDPI
		a.updateScale()
		// Apply the rectangle Windows recommends for the newly scaled monitor.
		if l != 0 {
			r := (*rect)(unsafe.Pointer(l))
			call(u, "SetWindowPos", h, 0, int(r.L), int(r.T), int(r.R-r.L), int(r.B-r.T), 0x0004|0x0010)
		}
		a.clearFonts()
		invalidate(h)
		return 0
	case 0x0005: // WM_SIZE
		invalidate(h)
		return 0
	case 0x001A: // WM_SETTINGCHANGE: high-contrast and accessibility preferences
		a.highContrast = readHighContrast()
		a.clearFonts()
		invalidate(h)
		return 0
	case 0x000F:
		var ps paint
		dc := call(u, "BeginPaint", h, P(unsafe.Pointer(&ps)))
		var r rect
		call(u, "GetClientRect", h, P(unsafe.Pointer(&r)))
		physicalW, physicalH := int(r.R), int(r.B)
		a.w = a.logical(physicalW)
		a.h = a.logical(physicalH)
		if physicalW > 0 && physicalH > 0 {
			mem := call(g, "CreateCompatibleDC", dc)
			bmp := call(g, "CreateCompatibleBitmap", dc, uintptr(physicalW), uintptr(physicalH))
			if mem != 0 && bmp != 0 {
				old := call(g, "SelectObject", mem, bmp)
				a.dc = mem
				a.render()
				call(g, "BitBlt", dc, 0, 0, uintptr(physicalW), uintptr(physicalH), mem, 0, 0, 0x00CC0020)
				call(g, "SelectObject", mem, old)
			} else {
				a.dc = dc
				a.render()
			}
			if bmp != 0 {
				call(g, "DeleteObject", bmp)
			}
			if mem != 0 {
				call(g, "DeleteDC", mem)
			}
		}
		call(u, "EndPaint", h, P(unsafe.Pointer(&ps)))
		return 0
	case 0x0014:
		return 1
	case 0x0201:
		x, y := int32(int16(l)), int32(int16(l>>16))
		for i := len(a.hits) - 1; i >= 0; i-- {
			b := a.hits[i]
			if x >= b.r.L && x < b.r.R && y >= b.r.T && y < b.r.B {
				a.keyboardFocus = -1
				b.f()
				break
			}
		}
		invalidate(h)
		return 0
	case 0x020A:
		a.scroll = max(0, a.scroll-int(int16(w>>16))/120*84)
		invalidate(h)
		return 0
	case 0x0100:
		switch w {
		case 9: // Tab / Shift+Tab keyboard navigation
			if len(a.focusables) > 0 {
				step := 1
				if call(u, "GetKeyState", 16)&0x8000 != 0 {
					step = -1
				}
				if a.keyboardFocus < 0 {
					if step > 0 {
						a.keyboardFocus = 0
					} else {
						a.keyboardFocus = len(a.focusables) - 1
					}
				} else {
					a.keyboardFocus = (a.keyboardFocus + step + len(a.focusables)) % len(a.focusables)
				}
			}
			invalidate(h)
			return 0
		case 13: // Enter activates the focused control
			if a.keyboardFocus >= 0 && a.keyboardFocus < len(a.focusables) {
				target := a.focusables[a.keyboardFocus]
				if target.focus != "" {
					a.focus = target.focus
				} else if target.action != nil {
					a.focus = ""
					target.action()
				}
				invalidate(h)
				return 0
			}
		case 27: // Escape leaves text entry / modal focus
			a.focus = ""
			invalidate(h)
			return 0
		case 0x74: // F5 sync enabled accounts
			state, _ := a.e.Snapshot()
			started := 0
			for _, account := range state.Accounts {
				if account.Enabled {
					if err := a.e.RefreshAccount(account.ID); err == nil {
						started++
					}
				}
			}
			a.notice = fmt.Sprintf("Sync requested for %d enabled workspace(s).", started)
			invalidate(h)
			return 0
		case 70: // Ctrl+F focuses search
			if call(u, "GetKeyState", 17)&0x8000 != 0 {
				if a.page != "VPS management" && a.page != "Activity history" {
					a.page = "VPS management"
					a.scroll = 0
				}
				a.focus = "search"
				invalidate(h)
				return 0
			}
		case 86: // Ctrl+V
			if a.focus != "" && call(u, "GetKeyState", 17)&0x8000 != 0 {
				a.paste(h)
				invalidate(h)
				return 0
			}
		}
	case 0x0102:
		if a.focus != "" {
			a.char(uint16(w))
			invalidate(h)
		}
		return 0
	case 0x0113:
		select {
		case msg := <-a.uiMsg:
			if strings.HasPrefix(msg, "MIGRATION_SSH|") {
				parts := strings.SplitN(msg, "|", 4)
				if len(parts) == 4 {
					a.notice = fmt.Sprintf("Migration complete: %s SSH aliases refreshed, %s failed. %s", parts[1], parts[2], parts[3])
				}
			} else if strings.HasPrefix(msg, "SSH_DIAG|") {
				a.sshDiagnosticBusy = false
				var report sshdiag.Report
				if err := json.Unmarshal([]byte(strings.TrimPrefix(msg, "SSH_DIAG|")), &report); err != nil {
					a.notice = "Could not read SSH diagnostic result: " + err.Error()
				} else {
					a.sshDiagnosticReport = &report
					a.notice = fmt.Sprintf("SSH diagnostics completed: %d checks.", len(report.Checks))
				}
			} else if strings.HasPrefix(msg, "UPDATE_CHECK|") {
				a.updateBusy = false
				var payload struct {
					Result update.Result `json:"result"`
					Error  string        `json:"error"`
				}
				if err := json.Unmarshal([]byte(strings.TrimPrefix(msg, "UPDATE_CHECK|")), &payload); err != nil {
					a.updateStatus = "Could not parse update response: " + err.Error()
				} else if payload.Error != "" {
					a.updateStatus = payload.Error
					a.updateResult = nil
				} else {
					a.updateResult = &payload.Result
					if payload.Result.Newer {
						a.updateStatus = "Signed update available: v" + payload.Result.Manifest.Version
					} else {
						a.updateStatus = "This application is up to date. Latest signed version: v" + payload.Result.Manifest.Version
					}
				}
			} else if strings.HasPrefix(msg, "METRICS|") {
				parts := strings.SplitN(msg, "|", 4)
				a.metricsBusy = false
				if len(parts) == 4 {
					a.metricsMachine = parts[1]
					if parts[2] == "OK" {
						a.metricsRaw = parts[3]
						a.metricsError = ""
						a.notice = "Provider metrics updated."
					} else {
						a.metricsError = parts[3]
						a.notice = "Metrics request failed: " + parts[3]
					}
				}
			} else if strings.HasPrefix(msg, "USAGE|") {
				parts := strings.SplitN(msg, "|", 4)
				a.usageBusy = false
				if len(parts) == 4 {
					a.usageAccount = parts[1]
					if parts[2] == "OK" {
						a.usageRaw = parts[3]
						a.usageError = ""
						a.usageLoadedAt = time.Now()
						a.notice = "Workspace usage updated."
					} else {
						a.usageError = parts[3]
						a.notice = "Workspace usage request failed: " + parts[3]
					}
				}
			} else if strings.HasPrefix(msg, "COOLDOWN_SSH|") {
				parts := strings.SplitN(msg, "|", 4)
				if len(parts) == 4 {
					delete(a.cooldownSSHBusy, parts[1])
					if parts[2] == "OK" {
						a.notice = "Cooldown ended. Refreshed SSH certificate and opened one connection attempt: " + parts[3]
						a.notify("SSH reconnect launched", parts[3])
					} else {
						a.notice = "Cooldown ended, but automatic SSH reconnect failed: " + parts[3]
						a.notify("SSH reconnect needs attention", parts[3])
					}
				}
			} else {
				a.notice = msg
				a.connecting = false
				a.sshBusy = false
				if strings.HasPrefix(msg, "API key replaced") {
					a.selectedAccount = ""
					a.replaceKey = false
					a.name = ""
				}
				if strings.HasPrefix(msg, "Connected") {
					a.notify("InstaBox account", "Account connected and inventory synchronized.")
				}
			}
		default:
		}
		a.processCooldownReady()
		state, _ := a.e.Snapshot()
		for _, op := range state.Operations {
			old, seen := a.lastOpStates[op.ID]
			a.lastOpStates[op.ID] = op.State
			if seen && old != op.State && (op.State == "SUCCEEDED" || op.State == "FAILED" || op.State == "RECONCILIATION_REQUIRED" || op.State == "TIMED_OUT") {
				kind := "operation_success"
				if op.State != "SUCCEEDED" {
					kind = "operation_failure"
				}
				a.notifyEvent(kind, "VPS "+op.Action+" · "+op.State, op.ProviderMachineID+" · "+op.Error)
			}
		}
		for _, account := range state.Accounts {
			old, seen := a.lastAccountHealth[account.ID]
			a.lastAccountHealth[account.ID] = account.Health
			degraded := !account.Enabled || account.RateLimitedUntil.After(time.Now()) || account.LastSync.IsZero() || strings.Contains(strings.ToLower(account.Health), "failed") || strings.Contains(strings.ToLower(account.Health), "unavailable") || strings.Contains(strings.ToLower(account.Health), "reconnect")
			if seen && old != account.Health && degraded {
				a.notifyEvent("account_degraded", "InstaBox workspace needs attention", account.Name+" · "+account.Health)
			}
		}
		for _, machine := range state.Machines {
			if machine.Demo || machine.SSHCertificateExpiresAt.IsZero() || machine.SSHCertificateExpiresAt.Before(time.Now()) || machine.SSHCertificateExpiresAt.After(time.Now().Add(24*time.Hour)) {
				continue
			}
			if !machine.SSHCertificateExpiryNotifiedAt.IsZero() && time.Since(machine.SSHCertificateExpiryNotifiedAt) < 24*time.Hour {
				continue
			}
			if a.notifyEvent("certificate_expiry", "SSH certificate expiring", machine.Name+" · expires "+machine.SSHCertificateExpiresAt.Local().Format("2006-01-02 15:04 MST")) {
				_ = a.e.MarkCertificateExpiryNotified(machine.ID, time.Now().UTC())
			}
		}
		invalidate(h)
		return 0
	case 0x8001:
		if l == 0x0202 {
			call(u, "ShowWindow", h, 5)
			call(u, "SetForegroundWindow", h)
			invalidate(h)
		}
		if l == 0x0205 || l == 0x007B {
			a.showTrayMenu()
		}
		return 0
	case 0x0010:
		if a.trayAdded && !a.exitRequested {
			call(u, "ShowWindow", h, 0)
			a.notify("Monitoring continues", "InstaBox Control Center is still monitoring in the system tray.")
			return 0
		}
		call(u, "DestroyWindow", h)
		return 0
	case 0x0002:
		call(u, "KillTimer", h, 1)
		if a.trayAdded {
			a.tray(2, "", "")
			a.trayAdded = false
		}
		if a.appIcon != 0 {
			call(u, "DestroyIcon", a.appIcon)
			a.appIcon = 0
		}
		call(u, "PostQuitMessage", 0)
		return 0
	}
	return call(u, "DefWindowProcW", h, uintptr(m), w, l)
}
func (a *UI) char(c uint16) {
	var p *string
	switch a.focus {
	case "search":
		p = &a.query
	case "name":
		p = &a.name
	case "key":
		p = &a.key
	case "backupPassphrase":
		p = &a.backupPassphrase
	case "backupPassphraseConfirm":
		p = &a.backupPassphraseConfirm
	case "sshAlias":
		p = &a.sshAlias
	case "sshSearch":
		p = &a.sshQuery
	case "scheduleTime":
		p = &a.scheduleTime
	case "scheduleZone":
		p = &a.scheduleZone
	case "scheduleDays":
		p = &a.scheduleDays
	case "newGroupName":
		p = &a.newGroupName
	case "organizationTags":
		p = &a.organizationTags
	case "savedViewName":
		p = &a.savedViewName
	case "viewTag":
		p = &a.viewTag
	case "updateManifestURL":
		p = &a.updateManifestURL
	case "quietStart":
		p = &a.quietStart
	case "quietEnd":
		p = &a.quietEnd
	case "quietZone":
		p = &a.quietZone
	case "cooldownWarningMinutes":
		p = &a.cooldownWarningMinutes
	default:
		return
	}
	if c == 8 {
		rs := []rune(*p)
		if len(rs) > 0 {
			*p = string(rs[:len(rs)-1])
		}
		return
	}
	if c >= 32 && len(*p) < 4096 && !(c >= 0xD800 && c <= 0xDFFF) {
		*p += string(rune(c))
	}
}
func (a *UI) px(v int) int {
	s := a.scale
	if s <= 0 {
		s = 1
	}
	return int(math.Round(float64(v) * s))
}
func (a *UI) logical(v int) int {
	s := a.scale
	if s <= 0 {
		s = 1
	}
	return int(math.Round(float64(v) / s))
}
func (a *UI) updateScale() {
	dpiScale := float64(a.dpi) / 96.0
	if dpiScale <= 0 {
		dpiScale = 1
	}
	if a.userScale < 0.75 || a.userScale > 1.75 {
		a.userScale = 1
	}
	a.scale = dpiScale * a.userScale
}
func (a *UI) loadUIScale() {
	b, err := os.ReadFile(filepath.Join(a.dir, "ui-scale.txt"))
	if err != nil {
		return
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(string(b)), 64)
	if err == nil && v >= 0.75 && v <= 1.75 {
		a.userScale = v
	}
}
func (a *UI) saveUIScale() error {
	value := strconv.FormatFloat(a.userScale, 'f', 2, 64)
	return os.WriteFile(filepath.Join(a.dir, "ui-scale.txt"), []byte(value+"\n"), 0600)
}
func (a *UI) loadNotificationSetting() {
	b, err := os.ReadFile(filepath.Join(a.dir, "notifications-enabled.txt"))
	if err != nil {
		return
	}
	a.notificationsEnabled = strings.TrimSpace(string(b)) != "false"
}
func (a *UI) saveNotificationSetting() error {
	value := "true\n"
	if !a.notificationsEnabled {
		value = "false\n"
	}
	return os.WriteFile(filepath.Join(a.dir, "notifications-enabled.txt"), []byte(value), 0600)
}

// loadStartupSetting reads the current user's Run registry entry. The registry
// is the source of truth, so the Settings page reflects what Windows will run.
func (a *UI) loadStartupSetting() {
	enabled, minimized, err := startup.Current()
	if err != nil {
		a.notice = "Could not read Windows startup setting: " + err.Error()
		return
	}
	a.startAtLogin = enabled
	a.startMinimizedAtLogin = minimized
}

func (a *UI) applyStartupSetting(enabled, minimized bool) error {
	if minimized && !enabled {
		return fmt.Errorf("enable Run at Windows startup before selecting minimized startup")
	}
	if err := startup.Set(enabled, minimized); err != nil {
		return err
	}
	a.startAtLogin = enabled
	a.startMinimizedAtLogin = minimized
	return nil
}
func (a *UI) clearFonts() {
	for _, f := range a.fonts {
		call(g, "DeleteObject", f)
	}
	a.fonts = map[string]uintptr{}
}
func (a *UI) box(x, y, w, h int, c uint32) {
	if w <= 0 || h <= 0 {
		return
	}
	x0, y0, x1, y1 := a.px(x), a.px(y), a.px(x+w), a.px(y+h)
	r := rect{int32(x0), int32(y0), int32(x1), int32(y1)}
	b := call(g, "CreateSolidBrush", rgb(c))
	call(u, "FillRect", a.dc, P(unsafe.Pointer(&r)), b)
	call(g, "DeleteObject", b)
}
func (a *UI) roundBox(x, y, w, h, radius int, fill, border uint32) {
	if w <= 0 || h <= 0 {
		return
	}
	x0, y0, x1, y1 := a.px(x), a.px(y), a.px(x+w), a.px(y+h)
	brush := call(g, "CreateSolidBrush", rgb(fill))
	pen := call(g, "CreatePen", 0, 1, rgb(border))
	oldBrush := call(g, "SelectObject", a.dc, brush)
	oldPen := call(g, "SelectObject", a.dc, pen)
	call(g, "RoundRect", a.dc, x0, y0, x1, y1, a.px(radius), a.px(radius))
	call(g, "SelectObject", a.dc, oldBrush)
	call(g, "SelectObject", a.dc, oldPen)
	call(g, "DeleteObject", brush)
	call(g, "DeleteObject", pen)
}
func (a *UI) panel(x, y, w, h int) {
	a.roundBox(x, y, w, h, 12, a.palette.panel, a.palette.edge)
}

// glyphCentered draws every Segoe MDL2 icon inside the same logical bounds used
// by its companion text. The previous helper added an implicit size+8 drawing
// rectangle to a caller-supplied top-left coordinate; that made icons sit lower
// than labels in navigation rows and content cards. Explicit slots make the
// alignment deterministic at every DPI and user scaling factor.
func (a *UI) glyphCentered(x, y, w, h, size int, code rune, color uint32) {
	if w <= 0 || h <= 0 {
		return
	}
	fontSize := max(1, a.px(size))
	maxFontSize := max(1, a.px(h)-a.px(4))
	if fontSize > maxFontSize {
		fontSize = maxFontSize
	}
	key := fmt.Sprintf("glyph/%d", fontSize)
	f := a.fonts[key]
	if f == 0 {
		f = call(g, "CreateFontW", uintptr(int64(-fontSize)), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, W("Segoe MDL2 Assets"))
		a.fonts[key] = f
	}
	old := call(g, "SelectObject", a.dc, f)
	call(g, "SetBkMode", a.dc, 1)
	call(g, "SetTextColor", a.dc, rgb(color))
	r := rect{int32(a.px(x)), int32(a.px(y)), int32(a.px(x + w)), int32(a.px(y + h))}
	// DT_CENTER | DT_VCENTER | DT_SINGLELINE | DT_NOPREFIX | DT_END_ELLIPSIS
	call(u, "DrawTextW", a.dc, W(string(code)), ^uintptr(0), P(unsafe.Pointer(&r)), 0x1|0x20|0x4|0x800|0x8000)
	call(g, "SelectObject", a.dc, old)
}
func fillRoundRectDC(dc uintptr, x, y, w, h, radius int, fill, border uint32) {
	brush := call(g, "CreateSolidBrush", rgb(fill))
	pen := call(g, "CreatePen", 0, 1, rgb(border))
	oldBrush := call(g, "SelectObject", dc, brush)
	oldPen := call(g, "SelectObject", dc, pen)
	call(g, "RoundRect", dc, x, y, x+w, y+h, radius, radius)
	call(g, "SelectObject", dc, oldBrush)
	call(g, "SelectObject", dc, oldPen)
	call(g, "DeleteObject", brush)
	call(g, "DeleteObject", pen)
}
func (a *UI) makeAppIcon() uintptr {
	const size = 64
	screen := call(u, "GetDC", 0)
	if screen == 0 {
		return 0
	}
	defer call(u, "ReleaseDC", 0, screen)
	dc := call(g, "CreateCompatibleDC", screen)
	if dc == 0 {
		return 0
	}
	defer call(g, "DeleteDC", dc)
	bmp := call(g, "CreateCompatibleBitmap", screen, size, size)
	if bmp == 0 {
		return 0
	}
	old := call(g, "SelectObject", dc, bmp)
	fillRoundRectDC(dc, 1, 1, 62, 62, 15, 0x121B2B, 0x34435D)
	fillRoundRectDC(dc, 12, 13, 40, 12, 4, 0x7585F5, 0x7585F5)
	fillRoundRectDC(dc, 12, 29, 40, 12, 4, 0x4B5FCF, 0x4B5FCF)
	fillRoundRectDC(dc, 12, 45, 40, 8, 4, 0x35B993, 0x35B993)
	for _, yy := range []int{17, 33, 47} {
		brush := call(g, "CreateSolidBrush", rgb(0xF3F5FF))
		oldBrush := call(g, "SelectObject", dc, brush)
		call(g, "Ellipse", dc, 43, yy, 47, yy+4)
		call(g, "SelectObject", dc, oldBrush)
		call(g, "DeleteObject", brush)
	}
	call(g, "SelectObject", dc, old)
	mask := call(g, "CreateBitmap", size, size, 1, 1, uintptr(0))
	if mask == 0 {
		call(g, "DeleteObject", bmp)
		return 0
	}
	info := iconInfo{FIcon: 1, HbmMask: mask, HbmColor: bmp}
	icon := call(u, "CreateIconIndirect", P(unsafe.Pointer(&info)))
	call(g, "DeleteObject", mask)
	call(g, "DeleteObject", bmp)
	return icon
}
func (a *UI) text(x, y, w, h, size int, bold bool, c uint32, s string) {
	if w <= 0 || h <= 0 {
		return
	}
	fontSize := max(1, a.px(size))
	key := fmt.Sprintf("%d/%t", fontSize, bold)
	f := a.fonts[key]
	if f == 0 {
		weight := uintptr(400)
		if bold {
			weight = 600
		}
		f = call(g, "CreateFontW", uintptr(int64(-fontSize)), 0, 0, 0, weight, 0, 0, 0, 1, 0, 0, 5, 0, W("Segoe UI"))
		a.fonts[key] = f
	}
	old := call(g, "SelectObject", a.dc, f)
	call(g, "SetBkMode", a.dc, 1)
	call(g, "SetTextColor", a.dc, rgb(c))
	r := rect{int32(a.px(x)), int32(a.px(y)), int32(a.px(x + w)), int32(a.px(y + h))}
	call(u, "DrawTextW", a.dc, W(s), ^uintptr(0), P(unsafe.Pointer(&r)), 0x20|0x4|0x800|0x8000)
	call(g, "SelectObject", a.dc, old)
}
func (a *UI) textCentered(x, y, w, h, size int, bold bool, c uint32, s string) {
	if w <= 0 || h <= 0 {
		return
	}
	fontSize := max(1, a.px(size))
	key := fmt.Sprintf("%d/%t", fontSize, bold)
	f := a.fonts[key]
	if f == 0 {
		weight := uintptr(400)
		if bold {
			weight = 600
		}
		f = call(g, "CreateFontW", uintptr(int64(-fontSize)), 0, 0, 0, weight, 0, 0, 0, 1, 0, 0, 5, 0, W("Segoe UI"))
		a.fonts[key] = f
	}
	old := call(g, "SelectObject", a.dc, f)
	call(g, "SetBkMode", a.dc, 1)
	call(g, "SetTextColor", a.dc, rgb(c))
	r := rect{int32(a.px(x)), int32(a.px(y)), int32(a.px(x + w)), int32(a.px(y + h))}
	call(u, "DrawTextW", a.dc, W(s), ^uintptr(0), P(unsafe.Pointer(&r)), 0x20|0x4|0x800|0x8000|0x1)
	call(g, "SelectObject", a.dc, old)
}

func (a *UI) statusPill(x, y, w, h int, label string, color uint32) {
	a.roundBox(x, y, w, h, h/2, a.palette.panel, color)
	a.textCentered(x+7, y, w-14, h, 10, true, color, label)
}

func (a *UI) click(x, y, w, h int, f func()) {
	if y < 0 || y+h > a.h {
		return
	}
	x0, y0, x1, y1 := a.px(x), a.px(y), a.px(x+w), a.px(y+h)
	a.hits = append(a.hits, hit{rect{int32(x0), int32(y0), int32(x1), int32(y1)}, f})
}
func (a *UI) button(x, y, w, h int, s string, primary bool, f func()) {
	if y < 0 || y+h > a.h {
		return
	}
	c, edge, fg := a.palette.panel, a.palette.edge, a.palette.fg
	if primary {
		c, edge, fg = a.palette.accent, a.palette.accent, a.palette.bg
	}
	idx := len(a.focusables)
	if idx == a.keyboardFocus {
		edge = a.palette.accent
	}
	a.roundBox(x, y, w, h, 9, c, edge)
	a.textCentered(x+8, y, w-16, h, 12, true, fg, s)
	a.focusables = append(a.focusables, focusTarget{label: s, action: f})
	a.click(x, y, w, h, func() {
		a.focus = ""
		if f != nil {
			f()
		}
	})
}
func (a *UI) input(x, y, w int, label, value, focus string) {
	if y+62 < 0 || y+62 > a.h {
		return
	}
	a.text(x, y, w, 24, 12, true, a.palette.muted, label)
	idx := len(a.focusables)
	border := a.palette.edge
	if idx == a.keyboardFocus || a.focus == focus {
		border = a.palette.accent
	}
	a.roundBox(x, y+26, w, 36, 7, a.palette.panel, border)
	v := value
	if focus == "key" || focus == "backupPassphrase" || focus == "backupPassphraseConfirm" {
		v = strings.Repeat("•", len([]rune(value)))
	}
	if a.focus == focus {
		v += "|"
	}
	a.text(x+10, y+26, w-20, 36, 15, false, a.palette.fg, v)
	a.focusables = append(a.focusables, focusTarget{label: label, focus: focus})
	a.click(x, y+26, w, 36, func() { a.focus = focus })
}
func displayMachineStatus(m core.Machine) string {
	health := strings.ToLower(m.Health)
	if strings.Contains(health, "api unavailable") {
		return "API UNAVAILABLE"
	}
	if strings.Contains(health, "account disabled") {
		return "ACCOUNT DISABLED"
	}
	if strings.Contains(health, "reconnect required") || strings.Contains(health, "reconnecting") {
		return "RECONNECT REQUIRED"
	}
	if m.Uncertain {
		return "STALE / " + m.State
	}
	if m.CooldownUntil.After(time.Now()) {
		return "COOLDOWN · " + core.CooldownRemaining(time.Until(m.CooldownUntil))
	}
	return m.State
}
func (a *UI) color(m core.Machine) uint32 {
	if m.Uncertain || m.CooldownUntil.After(time.Now()) {
		return a.palette.amber
	}
	switch m.State {
	case "RUNNING":
		return a.palette.green
	case "PAUSED":
		return a.palette.amber
	case "FAILED":
		return a.palette.red
	}
	return a.palette.muted
}
func (a *UI) result(err error, ok string) {
	if err != nil {
		a.notice = err.Error()
	} else {
		a.notice = ok
	}
}
func (a *UI) ask(s string, f func()) {
	if call(u, "MessageBoxW", a.hwnd, W(s), W("Confirm VPS operation"), 0x24) == 6 {
		f()
	}
}
func (a *UI) render() {
	s, err := a.e.Snapshot()
	a.palette = palette(s.Light, a.highContrast)
	p := a.palette
	a.hits = nil
	a.focusables = nil
	a.box(0, 0, a.w, a.h, p.bg)
	sidebarW := 208
	if a.w < 900 {
		sidebarW = 68
	}
	a.box(0, 0, sidebarW, a.h, p.side)
	a.box(sidebarW-1, 0, 1, a.h, p.edge)
	a.glyphCentered(12, 16, 36, 34, 25, 0xE753, p.accent)
	if sidebarW > 100 {
		a.text(55, 18, 150, 32, 22, true, p.fg, "INSTABOX")
		if a.h >= 560 {
			a.text(56, 48, 150, 20, 10, true, p.muted, "CONTROL CENTER")
			a.text(22, 82, 180, 18, 9, true, p.muted, "NAVIGATION")
		}
	}
	type navItem struct {
		name  string
		glyph rune
	}
	pages := []navItem{{"Overview", 0xE80F}, {"Fleet health", 0xE9D9}, {"VPS management", 0xE964}, {"VPS organization", 0xE8D2}, {"SSH aliases", 0xE756}, {"SSH diagnostics", 0xE8A5}, {"VPS details", 0xE8A5}, {"Accounts", 0xE77B}, {"Scheduled tasks", 0xE787}, {"Operation queue", 0xE823}, {"Activity history", 0xE81C}, {"Runtime reports", 0xE9D2}, {"Runtime & cooldown", 0xE787}, {"VPS metrics", 0xE9D2}, {"Workspace usage", 0xE9D2}, {"Diagnostics & updates", 0xE946}, {"Settings", 0xE713}}
	rowH, navGap, navStart := 32, 34, 100
	if a.h < 700 {
		rowH, navGap, navStart = 25, 27, 70
	}
	if a.h < 560 {
		navStart = 60
	}
	fitGap := (a.h - navStart - 76) / len(pages)
	if fitGap < navGap {
		navGap = max(16, fitGap)
		rowH = max(14, navGap-2)
	}
	for i, item := range pages {
		v := item.name
		y := navStart + i*navGap
		if y+rowH > a.h-56 {
			continue
		}
		if a.page == v {
			a.roundBox(8, y, sidebarW-16, rowH-2, 8, p.selected, p.selected)
			a.box(8, y+5, 3, rowH-12, p.accent)
		}
		idx := len(a.focusables)
		if idx == a.keyboardFocus {
			focusFill := p.side
			if a.page == v {
				focusFill = p.selected
			}
			// Draw focus decoration before text and glyphs so it never obscures labels.
			a.roundBox(8, y, sidebarW-16, rowH-2, 8, focusFill, p.accent)
		}
		iconColor := p.muted
		if a.page == v {
			iconColor = p.accent
		}
		a.glyphCentered(12, y, 32, rowH-2, 17, item.glyph, iconColor)
		if sidebarW > 100 {
			a.text(49, y, sidebarW-61, rowH-2, 12, a.page == v, p.fg, v)
		}
		a.focusables = append(a.focusables, focusTarget{label: v, action: func() { a.page = v; a.scroll = 0; a.focus = "" }})
		a.click(8, y, sidebarW-16, rowH-2, func() { a.page = v; a.scroll = 0; a.focus = "" })
	}
	if sidebarW > 100 {
		a.text(22, a.h-67, 170, 24, 12, true, p.green, "● Native Windows UI")
		a.text(22, a.h-40, 170, 20, 11, false, p.muted, core.Version)
	} else {
		a.text(18, a.h-38, 40, 22, 10, true, p.muted, "1.0")
	}
	x := sidebarW + 24
	ww := a.w - x - 24
	a.box(sidebarW, 0, a.w-sidebarW, 55, p.side)
	a.text(x, 0, max(120, ww-270), 55, 13, true, p.muted, "Infrastructure / "+a.page)
	a.statusPill(a.w-238, 11, 214, 33, "LIVE WRITES ENABLED", p.green)
	a.glyphCentered(x, 70, 30, 44, 25, pageGlyph(a.page), p.accent)
	a.text(x+38, 70, ww-38, 44, 28, true, p.fg, a.page)
	scopeText := "Live provider inventory · Lifecycle controls enabled · Runtime is application-tracked, not provider billing"
	a.text(x, 117, ww, 24, 12, false, p.muted, scopeText)
	if ww < 430 {
		a.text(x, 150, ww, 60, 15, false, p.amber, "Enlarge the window or reduce application scaling to use this page.")
		return
	}
	switch a.page {
	case "Overview":
		a.overview(s, x, 155, ww)
	case "Fleet health":
		a.fleetHealth(s, x, 155, ww)
	case "VPS organization":
		a.organization(s, x, 155, ww)
	case "SSH diagnostics":
		a.sshDiagnostics(s, x, 155, ww)
	case "Diagnostics & updates":
		a.diagnosticsAndUpdates(s, x, 155, ww)
	case "VPS management":
		a.machines(s, x, 155, ww)
	case "SSH aliases":
		a.sshAliases(s, x, 155, ww)
	case "VPS details":
		a.machineDetails(s, x, 155, ww)
	case "Accounts":
		a.accounts(s, x, 155, ww)
	case "Scheduled tasks":
		a.tasks(s, x, 155, ww)
	case "Operation queue":
		a.operations(s, x, 155, ww)
	case "Activity history":
		a.events(s, x, 155, ww)
	case "Runtime reports":
		a.reports(s, x, 155, ww)
	case "Runtime & cooldown":
		a.cooldownManager(s, x, 155, ww)
	case "VPS metrics":
		a.metrics(s, x, 155, ww)
	case "Workspace usage":
		a.workspaceUsage(s, x, 155, ww)
	case "Settings":
		a.settings(s, x, 155, ww)
	}
	if len(a.focusables) == 0 {
		a.keyboardFocus = -1
	} else if a.keyboardFocus >= len(a.focusables) {
		a.keyboardFocus = len(a.focusables) - 1
	}
	a.box(sidebarW, a.h-34, a.w-sidebarW, 34, p.side)
	status := a.notice
	if err != "" {
		status = err
	}
	if status == "" {
		if len(s.Accounts) == 0 {
			status = "No InstaBox accounts connected · connect an API key to load actual provider inventory"
		} else if a.liveActionsEnabled {
			status = "Live monitoring and lifecycle controls enabled · Manual actions remain confirmation-gated · Interrupted operations are never replayed"
		} else {
			status = "Live monitoring unavailable · check application authorization state"
		}
	}
	a.text(x, a.h-34, ww, 34, 12, false, p.muted, status)
}
func pageGlyph(page string) rune {
	switch page {
	case "Overview":
		return 0xE80F
	case "Fleet health":
		return 0xE9D9
	case "VPS organization":
		return 0xE8D2
	case "SSH diagnostics":
		return 0xE8A5
	case "Diagnostics & updates":
		return 0xE946
	case "VPS management":
		return 0xE964
	case "SSH aliases":
		return 0xE756
	case "VPS details":
		return 0xE8A5
	case "Accounts":
		return 0xE77B
	case "Scheduled tasks":
		return 0xE787
	case "Operation queue":
		return 0xE823
	case "Activity history":
		return 0xE81C
	case "Runtime reports":
		return 0xE9D2
	case "Runtime & cooldown":
		return 0xE787
	case "VPS metrics":
		return 0xE9D2
	case "Workspace usage":
		return 0xE9D2
	default:
		return 0xE713
	}
}

func (a *UI) overview(s core.State, x, y, w int) {
	p := a.palette
	ms := core.Filter(s, "", "ALL", a.live)
	running, paused := 0, 0
	var total time.Duration
	now := time.Now()
	for _, m := range ms {
		if m.State == "RUNNING" && !m.Uncertain {
			running++
		}
		if m.State == "PAUSED" && !m.Uncertain {
			paused++
		}
		total += a.e.RuntimeTotal(m.ID, core.Today(now), now)
	}
	cw := (w - 36) / 4
	labels := []string{"MACHINES", "RUNNING", "PAUSED", "RUNTIME TODAY"}
	values := []string{fmt.Sprint(len(ms)), fmt.Sprint(running), fmt.Sprint(paused), core.Duration(total)}
	for i := 0; i < 4; i++ {
		xx := x + i*(cw+12)
		a.panel(xx, y, cw, 106)
		a.text(xx+15, y+10, cw-30, 24, 12, true, p.muted, labels[i])
		a.text(xx+15, y+39, cw-30, 49, 23, true, []uint32{p.fg, p.green, p.amber, p.accent}[i], values[i])
	}
	y += 122
	a.panel(x, y, w, 120)
	a.text(x+18, y+8, w-36, 34, 18, true, p.fg, "Fleet distribution")
	a.box(x+18, y+55, w-36, 12, p.edge)
	if len(ms) > 0 {
		rw := (w - 36) * running / len(ms)
		pw := (w - 36) * paused / len(ms)
		a.box(x+18, y+55, rw, 12, p.green)
		a.box(x+18+rw, y+55, pw, 12, p.amber)
	}
	a.text(x+18, y+75, w-36, 28, 14, false, p.muted, fmt.Sprintf("%d running  •  %d paused  •  %d other / uncertain", running, paused, len(ms)-running-paused))
	y += 136
	if len(ms) == 0 {
		a.panel(x, y, w, 126)
		a.text(x+16, y+12, w-32, 28, 17, true, p.fg, "Your live fleet is empty")
		a.text(x+16, y+46, w-32, 66, 13, false, p.muted, "No fictional VPS instances are shown. Open Accounts to connect an InstaBox API key; the dashboard will populate only from the provider's returned inventory.")
		return
	}
	a.text(x, y, w, 34, 20, true, p.fg, "Per-VPS running-time ranking")
	y += 40
	ranking := append([]core.Machine(nil), ms...)
	sort.Slice(ranking, func(i, j int) bool { return a.e.CurrentDuration(ranking[i].ID) > a.e.CurrentDuration(ranking[j].ID) })
	for i, m := range ranking {
		if i >= 4 || y+34 > a.h-34 {
			break
		}
		a.text(x+12, y, w/3, 32, 14, true, p.fg, m.Name)
		status := displayMachineStatus(m)
		a.text(x+w/3, y, w/3, 32, 13, false, a.color(m), status+" · "+core.AccountName(s, m.Account))
		a.text(x+2*w/3, y, w/3, 32, 14, false, p.muted, core.Duration(a.e.CurrentDuration(m.ID)))
		a.box(x, y+33, w, 1, p.edge)
		y += 36
	}
	if y+132 <= a.h-34 {
		y += 6
		a.panel(x, y, w, 126)
		a.text(x+14, y+5, w-28, 25, 16, true, p.fg, "Account health and runtime")
		col := w / 3
		shown := 0
		for _, ac := range s.Accounts {
			if ac.Demo {
				continue
			}
			if shown >= 3 {
				break
			}
			count, running := 0, 0
			var accountRuntime time.Duration
			for _, machine := range ms {
				if machine.Account == ac.ID {
					count++
					if machine.State == "RUNNING" && !machine.Uncertain {
						running++
					}
					accountRuntime += a.e.RuntimeTotal(machine.ID, core.Today(now), now)
				}
			}
			xx := x + shown*col
			status := ac.Health
			if !ac.Enabled {
				status = "Disabled"
			}
			a.text(xx+12, y+35, col-20, 20, 12, true, p.fg, ac.Name)
			a.text(xx+12, y+57, col-20, 18, 10, false, p.muted, fmt.Sprintf("%s · %d VPS · %d running", status, count, running))
			a.text(xx+12, y+79, col-20, 20, 11, false, p.accent, "Today: "+core.Duration(accountRuntime))
			shown++
		}
	}
}
func (a *UI) machines(s core.State, x, y, w int) {
	p := a.palette
	a.input(x, y, w/2-8, "SEARCH MACHINES", a.query, "search")
	states := []string{"ALL", "RUNNING", "PAUSED", "STOPPED"}
	for i, v := range states {
		v := v
		bw := (w/2 - 8) / 4
		a.button(x+w/2+i*bw, y+26, bw-3, 36, v, a.filter == v, func() { a.filter = v; a.activeSavedView = ""; a.scroll = 0 })
	}
	y += 77
	var ms []core.Machine
	if a.activeSavedView != "" {
		for _, view := range s.SavedViews {
			if view.ID == a.activeSavedView {
				if strings.TrimSpace(a.query) != "" {
					view.Query = a.query
				}
				ms = core.FilterSavedView(s, view, time.Now().UTC())
				break
			}
		}
		if a.activeSavedView != "" {
			a.button(x+w-132, y-36, 132, 28, "Clear saved view", false, func() { a.activeSavedView = ""; a.query = ""; a.filter = "ALL" })
		}
	} else {
		ms = core.Filter(s, a.query, a.filter, true)
	}
	if len(ms) == 0 {
		a.panel(x, y+4, w, 126)
		title := "No real VPS inventory found"
		message := "Connect an InstaBox API account to retrieve the machines that actually exist in its workspace. No sample or hypothetical VPS instances are generated."
		if len(s.Machines) > 0 {
			title = "No VPS matches this search"
			message = "Try a different search term or status filter. The application only displays machines returned by the connected InstaBox workspaces."
		} else if len(s.Accounts) > 0 {
			message = "No VPS instances were returned by the connected InstaBox workspaces. Use Accounts → Sync to refresh the provider inventory. No sample or hypothetical VPS instances are generated."
		}
		a.text(x+16, y+12, w-32, 28, 17, true, p.fg, title)
		a.text(x+16, y+46, w-32, 68, 13, false, p.muted, message)
		return
	}
	if a.sortByRuntime {
		sort.SliceStable(ms, func(i, j int) bool { return a.e.CurrentDuration(ms[i].ID) > a.e.CurrentDuration(ms[j].ID) })
	}
	var selected []string
	for _, m := range ms {
		if a.selectedIDs[m.ID] {
			selected = append(selected, m.ID)
		}
	}
	if len(selected) > 0 {
		a.button(x, y, 150, 34, "Pause selected", false, func() {
			ids := append([]string(nil), selected...)
			a.ask(fmt.Sprintf("Pause %d selected VPS instances? This sends real provider operations in live mode.", len(ids)), func() {
				errs := a.e.ActionBulk(ids, "Pause")
				if len(errs) > 0 {
					a.notice = fmt.Sprintf("Bulk pause: %d error(s): %v", len(errs), errs[0])
				} else {
					a.notice = fmt.Sprintf("Pause queued for %d selected VPS instances.", len(ids))
				}
			})
		})
		a.button(x+160, y, 150, 34, "Resume selected", false, func() {
			ids := append([]string(nil), selected...)
			a.ask(fmt.Sprintf("Resume %d selected VPS instances? This sends real provider operations in live mode.", len(ids)), func() {
				errs := a.e.ActionBulk(ids, "Resume")
				if len(errs) > 0 {
					a.notice = fmt.Sprintf("Bulk resume: %d error(s): %v", len(errs), errs[0])
				} else {
					a.notice = fmt.Sprintf("Resume queued for %d selected VPS instances.", len(ids))
				}
			})
		})
		a.button(x+320, y, 120, 34, "Clear selection", false, func() { a.selectedIDs = map[string]bool{} })
		a.text(x+455, y, w-620, 34, 12, false, p.muted, fmt.Sprintf("%d selected", len(selected)))
	} else {
		a.text(x, y, w-160, 34, 12, false, p.muted, "Select VPS rows using the checkbox, then use bulk pause/resume.")
	}
	sortLabel := "Sort: Name"
	if a.sortByRuntime {
		sortLabel = "Sort: Runtime"
	}
	a.button(x+w-150, y, 150, 34, sortLabel, a.sortByRuntime, func() { a.sortByRuntime = !a.sortByRuntime })
	y += 43
	if m, ok := core.Find(s, a.selected); ok && m.Demo == !a.live {
		a.panel(x, y, w, 145)
		a.text(x+12, y+5, w-24, 27, 18, true, p.fg, m.Name+"  /  "+m.State)
		a.text(x+12, y+33, w-24, 23, 12, false, p.muted, "Account: "+core.AccountName(s, m.Account)+"  ·  Current: "+core.Duration(a.e.CurrentDuration(m.ID))+"  ·  Lifetime: "+core.Duration(a.e.RuntimeTotal(m.ID, time.Time{}, time.Now())))
		a.text(x+12, y+56, w-24, 19, 11, false, p.muted, "Template: "+m.Template+"  ·  Region: "+m.Region+"  ·  "+m.Health+"  ·  Runtime: "+core.Confidence(m))
		a.button(x+w-142, y+5, 130, 27, "Full details →", false, func() { a.page = "VPS details" })
		started, paused := "—", "—"
		if !m.LastStartedAt.IsZero() {
			started = m.LastStartedAt.Local().Format("2006-01-02 15:04")
		}
		if !m.LastPausedAt.IsZero() {
			paused = m.LastPausedAt.Local().Format("2006-01-02 15:04")
		}
		a.text(x+12, y+76, w-24, 18, 10, false, p.muted, "Last observed running: "+started+"  ·  Last observed paused: "+paused)
		bx := x + 12
		if m.State == "RUNNING" && !m.Uncertain {
			if m.Demo || a.liveActionsEnabled {
				a.button(bx, y+101, 105, 30, "Pause", false, func() {
					a.ask("Pause VPS "+m.Name+"?", func() { a.result(a.e.Action(m.ID, "Pause"), "Pause operation queued or demo action completed") })
				})
				bx += 114
			}
		} else if m.State == "PAUSED" && !m.Uncertain {
			if m.Demo || a.liveActionsEnabled {
				a.button(bx, y+101, 105, 30, "Resume", false, func() {
					a.ask("Resume VPS "+m.Name+"?", func() { a.result(a.e.Action(m.ID, "Resume"), "Resume operation queued or demo action completed") })
				})
				bx += 114
			}
		}
		if (m.Demo || a.liveActionsEnabled) && !m.Uncertain && (m.State == "RUNNING" || m.State == "PAUSED") {
			act := "Pause"
			if m.State == "PAUSED" {
				act = "Resume"
			}
			a.button(bx, y+101, 145, 30, "Schedule in 1 min", false, func() {
				at := time.Now().Add(time.Minute)
				preview, err := a.e.PreviewOneTimeSchedule(m.ID, act, at, time.Now())
				if err != nil {
					a.notice = err.Error()
					return
				}
				if !preview.Eligible {
					a.notice = "Schedule preview blocked: " + strings.Join(preview.Reasons, " · ")
					return
				}
				a.ask("Preview: "+act+" "+m.Name+" at "+at.Local().Format("15:04:05 MST")+". Continue?", func() { a.result(a.e.Schedule(m.ID, act, at), "One-time schedule created") })
			})
		}
		y += 157
	}
	a.text(x+32, y, w/3-30, 27, 12, true, p.muted, "MACHINE / ACCOUNT")
	a.text(x+w/3, y, w/4-8, 27, 12, true, p.muted, "STATUS")
	a.text(x+w*7/12, y, w/5, 27, 12, true, p.muted, "CURRENT SESSION")
	a.text(x+w*4/5, y, w/5, 27, 12, true, p.muted, "LIFETIME")
	y += 29
	start := min(a.scroll/46, max(0, len(ms)-1))
	for _, m := range ms[start:] {
		if y+46 > a.h-34 {
			break
		}
		m := m
		c := p.panel
		if m.ID == a.selected {
			c = p.selected
		}
		a.box(x, y, w, 44, c)
		a.box(x+8, y+12, 17, 17, p.edge)
		if a.selectedIDs[m.ID] {
			a.box(x+10, y+14, 13, 13, p.accent)
			a.text(x+10, y+10, 16, 19, 13, true, p.bg, "✓")
		}
		a.text(x+34, y+1, w/3-40, 22, 14, true, p.fg, m.Name)
		meta := core.AccountName(s, m.Account)
		for _, group := range s.Groups {
			if group.ID == m.GroupID {
				meta += " · " + group.Name
				break
			}
		}
		if len(m.Tags) > 0 {
			meta += " · " + strings.Join(m.Tags, ",")
		}
		a.text(x+34, y+23, w/3-40, 19, 10, false, p.muted, meta)
		status := displayMachineStatus(m)
		a.text(x+w/3, y, w/4-8, 24, 12, true, a.color(m), status)
		a.text(x+w/3, y+22, w/4-8, 20, 10, false, p.muted, core.Confidence(m))
		a.text(x+w*7/12, y, w/5, 44, 12, false, p.fg, core.Duration(a.e.CurrentDuration(m.ID)))
		a.text(x+w*4/5, y, w/5-8, 44, 12, false, p.fg, core.Duration(a.e.RuntimeTotal(m.ID, time.Time{}, time.Now())))
		a.click(x+5, y+5, 24, 34, func() {
			if a.selectedIDs[m.ID] {
				delete(a.selectedIDs, m.ID)
			} else {
				a.selectedIDs[m.ID] = true
			}
		})
		a.click(x+31, y+2, w-35, 40, func() {
			a.selected = m.ID
			a.selectedGroup = m.GroupID
			a.organizationTags = strings.Join(m.Tags, ", ")
			a.focus = ""
		})
		y += 46
	}
}
func (a *UI) machineDetails(s core.State, x, y, w int) {
	p := a.palette
	m, ok := core.Find(s, a.selected)
	if !ok || m.Demo == a.live {
		a.panel(x, y, w, 90)
		a.text(x+16, y+12, w-32, 62, 15, false, p.muted, "Select a VPS from VPS management to inspect its runtime sessions, provider metadata and operation history.")
		return
	}
	now := time.Now()
	a.panel(x, y, w, 78)
	a.text(x+14, y+5, w-28, 28, 20, true, p.fg, m.Name+" · "+m.State)
	a.text(x+14, y+36, w-28, 26, 12, false, p.muted, "Account: "+core.AccountName(s, m.Account)+" · Provider ID: "+m.ProviderID+" · Confidence: "+core.Confidence(m))
	if m.State == "RUNNING" && !m.Uncertain && (m.Demo || a.liveActionsEnabled) {
		a.button(x+w-126, y+5, 112, 28, "Pause VPS", false, func() { a.ask("Pause "+m.Name+"?", func() { a.result(a.e.Action(m.ID, "Pause"), "Pause requested") }) })
	} else if m.State == "PAUSED" && !m.Uncertain && (m.Demo || a.liveActionsEnabled) {
		a.button(x+w-126, y+5, 112, 28, "Resume VPS", false, func() {
			a.ask("Resume "+m.Name+"?", func() { a.result(a.e.Action(m.ID, "Resume"), "Resume requested") })
		})
	}
	y += 91
	labels := []string{"CURRENT SESSION", "TODAY", "LAST 24 HOURS", "LAST 7 DAYS", "LAST 30 DAYS", "LIFETIME"}
	values := []string{core.Duration(a.e.CurrentDuration(m.ID)), core.Duration(a.e.RuntimeTotal(m.ID, core.Today(now), now)), core.Duration(a.e.RuntimeTotal(m.ID, now.Add(-24*time.Hour), now)), core.Duration(a.e.RuntimeTotal(m.ID, now.Add(-7*24*time.Hour), now)), core.Duration(a.e.RuntimeTotal(m.ID, now.Add(-30*24*time.Hour), now)), core.Duration(a.e.RuntimeTotal(m.ID, time.Time{}, now))}
	cw := (w - 25) / 3
	for i := 0; i < 6; i++ {
		xx := x + (i%3)*(cw+12)
		yy := y + (i/3)*72
		a.panel(xx, yy, cw, 64)
		a.text(xx+9, yy+5, cw-18, 19, 10, true, p.muted, labels[i])
		a.text(xx+9, yy+27, cw-18, 29, 17, true, p.fg, values[i])
	}
	y += 158
	a.panel(x, y, w, 78)
	started, paused, changed := "—", "—", "—"
	if !m.LastStartedAt.IsZero() {
		started = m.LastStartedAt.Local().Format("2006-01-02 15:04:05")
	}
	if !m.LastPausedAt.IsZero() {
		paused = m.LastPausedAt.Local().Format("2006-01-02 15:04:05")
	}
	if !m.LastStateChange.IsZero() {
		changed = m.LastStateChange.Local().Format("2006-01-02 15:04:05")
	}
	a.text(x+12, y+4, w-24, 22, 13, true, p.fg, "Machine metadata")
	a.text(x+12, y+29, w-24, 18, 10, false, p.muted, fmt.Sprintf("Provider state: %s · Template: %s · Region: %s · vCPU: %d · RAM: %d MiB · Disk: %d GiB", m.ProviderState, m.Template, m.Region, m.VCPUs, m.MemoryMiB, m.DiskGiB))
	a.text(x+12, y+49, w-24, 18, 10, false, p.muted, fmt.Sprintf("Last observed running: %s · Last observed paused: %s · Last state change: %s", started, paused, changed))
	y += 88
	a.text(x, y, w, 28, 17, true, p.fg, "Running-time sessions")
	y += 32
	if len(m.Sessions) == 0 {
		a.text(x+8, y, w-16, 28, 12, false, p.muted, "No verified running sessions recorded.")
		y += 32
	} else {
		for i := len(m.Sessions) - 1; i >= 0 && i >= len(m.Sessions)-12; i-- {
			if y+34 > a.h-34 {
				break
			}
			ss := m.Sessions[i]
			end := ss.End.Format("2006-01-02 15:04:05")
			duration := ss.End.Sub(ss.Start)
			if i == len(m.Sessions)-1 && m.State == "RUNNING" && !m.Uncertain {
				end = "Current"
				duration = now.Sub(ss.Start)
			}
			a.panel(x, y, w, 32)
			a.text(x+8, y, w/3, 32, 10, false, p.fg, ss.Start.Local().Format("2006-01-02 15:04:05"))
			a.text(x+w/3, y, w/4, 32, 10, false, p.muted, end)
			a.text(x+w*7/12, y, w/5, 32, 10, false, p.fg, core.Duration(duration))
			a.text(x+w*4/5, y, w/5-8, 32, 10, false, p.accent, ss.Confidence)
			y += 34
		}
	}
	if y+28 < a.h-34 {
		a.text(x, y, w, 28, 17, true, p.fg, "Recent operations")
		y += 31
	}
	for _, op := range s.Operations {
		if op.MachineID != m.ID {
			continue
		}
		if y+32 > a.h-34 {
			break
		}
		a.panel(x, y, w, 30)
		a.text(x+8, y, w/3, 30, 10, true, p.fg, op.Action)
		a.text(x+w/3, y, w/3, 30, 10, false, p.accent, op.State)
		a.text(x+w*2/3, y, w/3-8, 30, 10, false, p.muted, op.ProviderID)
		y += 32
	}
}

func (a *UI) accounts(s core.State, x, y, w int) {
	p := a.palette
	a.panel(x, y, w, 164)
	a.text(x+14, y+6, w-28, 29, 17, true, p.fg, "Connect an InstaBox API account")
	a.input(x+14, y+43, w/2-22, "ACCOUNT LABEL", a.name, "name")
	a.input(x+w/2, y+43, w/2-14, "API KEY · SECURELY SAVED TO WINDOWS CREDENTIAL MANAGER", a.key, "key")
	if a.selectedAccount != "" {
		if a.replaceKey {
			a.button(x+14, y+117, 210, 34, "Validate and replace key", true, func() {
				if a.connecting {
					return
				}
				aid, key := a.selectedAccount, a.key
				if strings.TrimSpace(key) == "" {
					a.notice = "Enter the replacement API key."
					return
				}
				a.key = ""
				a.connecting = true
				go func() {
					err := a.e.ReplaceAccountKey(aid, key)
					msg := "API key replaced and inventory synchronized."
					if err != nil {
						msg = err.Error()
					}
					select {
					case a.uiMsg <- msg:
					default:
					}
				}()
			})
		} else {
			a.button(x+14, y+117, 190, 34, "Save account label", true, func() {
				err := a.e.RenameAccount(a.selectedAccount, a.name)
				a.result(err, "Account label updated")
				if err == nil {
					a.selectedAccount = ""
					a.replaceKey = false
				}
			})
		}
		a.button(x+234, y+117, 100, 34, "Cancel", false, func() { a.selectedAccount = ""; a.replaceKey = false; a.name = ""; a.key = "" })
	} else {
		label := "Validate and connect"
		if a.connecting {
			label = "Connecting..."
		}
		a.button(x+14, y+117, 200, 34, label, true, func() {
			if a.connecting {
				return
			}
			name, key := a.name, a.key
			if strings.TrimSpace(name) == "" || strings.TrimSpace(key) == "" {
				a.notice = "Enter an account label and API key."
				return
			}
			a.key = ""
			a.focus = ""
			a.connecting = true
			go func() {
				err := a.e.Connect(name, key)
				msg := "Connected and synchronized. API key saved in Windows Credential Manager."
				if err != nil {
					msg = err.Error()
				}
				select {
				case a.uiMsg <- msg:
				default:
				}
			}()
		})
	}
	a.text(x+330, y+117, w-345, 34, 11, false, p.muted, "Key is never stored in the SQLite database. Use machines:read for monitoring. Use machines:write for pause/resume and SSH certificate/config generation (write includes read); delete scope is unnecessary.")
	y += 180
	if len(s.Accounts) == 0 {
		a.panel(x, y, w, 96)
		a.text(x+14, y+9, w-28, 25, 16, true, p.fg, "No InstaBox accounts connected")
		a.text(x+14, y+39, w-28, 48, 12, false, p.muted, "Add an API key above. Only VPS instances returned by the authenticated InstaBox workspace will appear in this application.")
		return
	}
	start := min(a.scroll/57, max(0, len(s.Accounts)-1))
	for _, ac := range s.Accounts[start:] {
		if y+53 > a.h-34 {
			break
		}
		ac := ac
		a.panel(x, y, w, 51)
		a.text(x+12, y, w/4-12, 25, 14, true, p.fg, ac.Name)
		a.text(x+12, y+24, w/4-12, 22, 10, false, p.muted, ac.ID[:min(16, len(ac.ID))])
		health := ac.Health
		if ac.RateLimitedUntil.After(time.Now().UTC()) {
			health = "RATE LIMITED · until " + ac.RateLimitedUntil.Local().Format("15:04:05 MST")
		} else if !ac.Enabled {
			health = "Disabled · " + health
		}
		a.text(x+w/4, y, w/3-45, 51, 12, false, p.muted, health)
		a.button(x+w-430, y+9, 70, 32, "Sync", false, func() { a.result(a.e.RefreshAccount(ac.ID), "Account synchronization requested") })
		toggleLabel := "Disable"
		if !ac.Enabled {
			toggleLabel = "Enable"
		}
		a.button(x+w-352, y+9, 72, 32, toggleLabel, false, func() { a.result(a.e.Toggle(ac.ID), "Account enabled state updated") })
		a.button(x+w-272, y+9, 72, 32, "Rename", false, func() { a.selectedAccount = ac.ID; a.replaceKey = false; a.name = ac.Name; a.focus = "name" })
		if !ac.Demo {
			a.button(x+w-192, y+9, 82, 32, "Replace key", false, func() { a.selectedAccount = ac.ID; a.replaceKey = true; a.name = ac.Name; a.key = ""; a.focus = "key" })
		}
		a.button(x+w-102, y+9, 90, 32, "Remove", false, func() {
			a.ask("Remove account "+ac.Name+"? VPS runtime and operation history will be retained. Its saved API credential will be deleted.", func() { a.result(a.e.RemoveAccount(ac.ID), "Account removed; machine history retained") })
		})
		y += 57
	}
}

type metricLine struct{ Label, Value string }

func flattenMetricValue(value any, prefix string, lines *[]metricLine, depth int) {
	if depth > 5 || len(*lines) >= 28 {
		return
	}
	switch v := value.(type) {
	case map[string]any:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			label := k
			if prefix != "" {
				label = prefix + " / " + k
			}
			flattenMetricValue(v[k], label, lines, depth+1)
		}
	case []any:
		if len(v) > 0 {
			// Metrics responses commonly wrap time-series points in samples/data.
			last := v[len(v)-1]
			if _, ok := last.(map[string]any); ok {
				flattenMetricValue(last, prefix+" (latest sample)", lines, depth+1)
			}
		}
	case float64:
		label := strings.ToLower(prefix)
		formatted := strconv.FormatFloat(v, 'f', 2, 64)
		if strings.Contains(label, "percent") || strings.Contains(label, "cpu") {
			formatted += " %"
		}
		if strings.Contains(label, "bytes") || strings.Contains(label, "memory") || strings.Contains(label, "disk") || strings.Contains(label, "network") || strings.Contains(label, "read") || strings.Contains(label, "write") {
			formatted = formatMetricNumber(v, label)
		}
		*lines = append(*lines, metricLine{Label: prefix, Value: formatted})
	case json.Number:
		n, err := v.Float64()
		if err == nil {
			flattenMetricValue(n, prefix, lines, depth+1)
		}
	case string:
		if strings.Contains(strings.ToLower(prefix), "time") || strings.Contains(strings.ToLower(prefix), "at") || strings.Contains(strings.ToLower(prefix), "timestamp") {
			*lines = append(*lines, metricLine{Label: prefix, Value: v})
		}
	}
}

func formatMetricNumber(v float64, label string) string {
	switch {
	case strings.Contains(label, "bytes") || strings.Contains(label, "memory") || strings.Contains(label, "disk") || strings.Contains(label, "network"):
		units := []string{"B", "KiB", "MiB", "GiB", "TiB"}
		n := v
		i := 0
		for n >= 1024 && i < len(units)-1 {
			n /= 1024
			i++
		}
		return strconv.FormatFloat(n, 'f', 2, 64) + " " + units[i]
	default:
		return strconv.FormatFloat(v, 'f', 2, 64)
	}
}

func (a *UI) loadMetrics(mid string, since time.Duration) {
	if a.metricsBusy {
		return
	}
	a.metricsBusy = true
	a.metricsError = ""
	a.metricsSince = since
	go func() {
		raw, err := a.e.FetchMetrics(mid, time.Now().Add(-since))
		if err != nil {
			a.uiMsg <- "METRICS|" + mid + "|ERROR|" + strings.ReplaceAll(err.Error(), "|", "/")
			return
		}
		a.uiMsg <- "METRICS|" + mid + "|OK|" + string(raw)
	}()
}

func (a *UI) loadUsage(accountID string) {
	if a.usageBusy {
		return
	}
	a.usageBusy = true
	a.usageAccount = accountID
	a.usageRaw = ""
	a.usageError = ""
	a.usageLoadedAt = time.Time{}
	go func() {
		raw, err := a.e.FetchUsage(accountID)
		if err != nil {
			a.uiMsg <- "USAGE|" + accountID + "|ERROR|" + strings.ReplaceAll(err.Error(), "|", "/")
			return
		}
		a.uiMsg <- "USAGE|" + accountID + "|OK|" + string(raw)
	}()
}

func (a *UI) workspaceUsage(s core.State, x, y, w int) {
	p := a.palette
	y -= a.scroll
	a.text(x, y, w, 26, 12, false, p.muted, "Provider-reported machine, snapshot, storage and quota usage. Each workspace is queried with its own API credential.")
	y += 38
	if len(s.Accounts) == 0 {
		a.panel(x, y, w, 154)
		a.glyphCentered(x+14, y+14, 38, 28, 25, 0xE77B, p.accent)
		a.text(x+64, y+14, w-82, 28, 18, true, p.fg, "Connect a workspace to get started")
		a.text(x+64, y+48, w-82, 52, 12, false, p.muted, "Usage is fetched directly from InstaBox. No sample values or estimated quotas are shown.")
		a.button(x+64, y+104, 164, 34, "Open Accounts", true, func() { a.page = "Accounts"; a.scroll = 0 })
		return
	}
	for _, ac := range s.Accounts {
		if y+68 < 0 {
			y += 78
			continue
		}
		if y > a.h-34 {
			break
		}
		a.panel(x, y, w, 68)
		a.glyphCentered(x+10, y+8, 34, 46, 23, 0xE77B, p.accent)
		nameW := max(120, w-390)
		a.text(x+52, y+8, nameW, 24, 14, true, p.fg, ac.Name)
		workspace := ac.Workspace
		if workspace == "" {
			workspace = "Workspace identity not available"
		}
		a.text(x+52, y+34, nameW, 20, 10, false, p.muted, workspace)
		stateLabel, stateColor := "CONNECTED", p.green
		if !ac.Enabled {
			stateLabel, stateColor = "DISABLED", p.amber
		} else if ac.RateLimitedUntil.After(time.Now()) {
			stateLabel, stateColor = "RATE LIMITED", p.amber
		} else if ac.Health != "Connected" && ac.Health != "" {
			stateLabel, stateColor = "CHECK STATUS", p.amber
		}
		a.statusPill(x+w-270, y+19, 112, 28, stateLabel, stateColor)
		loadLabel := "Load usage"
		if a.usageBusy && a.usageAccount == ac.ID {
			loadLabel = "Loading…"
		} else if a.usageAccount == ac.ID && a.usageRaw != "" {
			loadLabel = "Refresh usage"
		}
		a.button(x+w-146, y+15, 132, 38, loadLabel, !(a.usageBusy && a.usageAccount == ac.ID), func() { a.loadUsage(ac.ID) })
		y += 80

		if a.usageAccount != ac.ID {
			a.roundBox(x, y, w, 64, 9, p.side, p.edge)
			a.text(x+14, y+8, w-28, 21, 13, true, p.fg, "Usage not loaded")
			a.text(x+14, y+32, w-28, 24, 11, false, p.muted, "Select Load usage to retrieve the latest figures directly from this workspace.")
			y += 74
			continue
		}
		if a.usageBusy {
			a.roundBox(x, y, w, 66, 9, p.side, p.edge)
			a.text(x+14, y+8, w-28, 22, 13, true, p.accent, "Retrieving workspace usage…")
			a.text(x+14, y+34, w-28, 22, 11, false, p.muted, "Waiting for the provider response. This request does not change VPS state.")
			y += 76
			continue
		}
		if a.usageError != "" {
			a.roundBox(x, y, w, 78, 9, p.panel, p.red)
			a.text(x+14, y+7, w-190, 24, 13, true, p.red, "Usage request failed")
			a.text(x+14, y+32, w-190, 38, 11, false, p.muted, a.usageError)
			a.button(x+w-154, y+22, 138, 34, "Retry request", false, func() { a.loadUsage(ac.ID) })
			y += 88
			continue
		}
		if a.usageRaw == "" {
			a.roundBox(x, y, w, 64, 9, p.side, p.edge)
			a.text(x+14, y+8, w-28, 21, 13, true, p.fg, "Usage not loaded yet")
			a.text(x+14, y+32, w-28, 24, 11, false, p.muted, "Load usage to see provider-reported limits and current consumption.")
			y += 74
			continue
		}

		var decoded any
		decoder := json.NewDecoder(strings.NewReader(a.usageRaw))
		decoder.UseNumber()
		if err := decoder.Decode(&decoded); err != nil {
			a.roundBox(x, y, w, 76, 9, p.panel, p.red)
			a.text(x+14, y+8, w-28, 24, 13, true, p.red, "Could not read provider usage response")
			a.text(x+14, y+34, w-28, 34, 11, false, p.muted, err.Error())
			y += 86
			continue
		}
		lines := make([]metricLine, 0, 24)
		flattenMetricValue(decoded, "", &lines, 0)
		if len(lines) == 0 {
			a.roundBox(x, y, w, 76, 9, p.side, p.edge)
			a.text(x+14, y+8, w-28, 24, 13, true, p.fg, "No displayable usage fields")
			a.text(x+14, y+34, w-28, 34, 11, false, p.muted, "The provider response was retained, but it did not contain recognized numeric usage fields. No quota values have been inferred.")
			y += 86
			continue
		}
		stamp := "Provider response received"
		if !a.usageLoadedAt.IsZero() {
			stamp = "Response received " + a.usageLoadedAt.Local().Format("2006-01-02 15:04:05 MST")
		}
		a.text(x, y, w-12, 25, 15, true, p.fg, "Provider-reported usage")
		a.text(x+w-270, y, 258, 25, 10, false, p.muted, stamp)
		y += 32
		colGap := 12
		cardW := (w - colGap) / 2
		for i, line := range lines {
			col := i % 2
			row := i / 2
			cx := x + col*(cardW+colGap)
			cy := y + row*72
			if cy+62 < 0 || cy+62 > a.h-34 {
				continue
			}
			fill := p.panel
			if row%2 == 1 {
				fill = p.side
			}
			a.roundBox(cx, cy, cardW, 62, 9, fill, p.edge)
			a.text(cx+12, cy+6, cardW-24, 19, 10, false, p.muted, line.Label)
			a.text(cx+12, cy+27, cardW-24, 27, 14, true, p.fg, line.Value)
		}
		y += ((len(lines)+1)/2)*72 + 16
	}
	if y > a.h-42 {
		a.text(x, a.h-58, w, 18, 10, false, p.muted, "Scroll to view remaining workspaces and usage fields.")
	}
}

func (a *UI) processCooldownReady() {
	for _, m := range a.e.PendingCooldownWarnings() {
		if a.notifyEvent("cooldown_warning", "InstaBox cooldown ending soon", m.Name+" · "+core.CooldownRemaining(time.Until(m.CooldownUntil))+" remaining.") {
			_ = a.e.MarkCooldownWarningDelivered(m.ID)
		}
	}
	for _, m := range a.e.PendingCooldownNotifications() {
		title := "InstaBox cooldown complete"
		message := "Provider cooldown ended. Normal connection attempts may now be retried."
		if m.CooldownUntil.After(time.Now().UTC()) {
			title = "InstaBox runtime cooldown started"
			message = "Provider cooldown active · " + core.CooldownRemaining(time.Until(m.CooldownUntil)) + " remaining."
		}
		a.notice = m.Name + ": " + message
		kind := "cooldown_end"
		if m.CooldownUntil.After(time.Now().UTC()) {
			kind = "cooldown_start"
		}
		if a.notifyEvent(kind, title, m.Name+" · "+message) {
			_ = a.e.MarkCooldownNotificationDelivered(m.ID)
		}
	}
	for _, m := range a.e.PendingSSHReconnects() {
		if a.cooldownSSHBusy[m.ID] {
			continue
		}
		a.cooldownSSHBusy[m.ID] = true
		mid, alias := m.ID, m.SSHAlias
		go func() {
			var launchErr error
			if strings.TrimSpace(alias) == "" {
				launchErr = fmt.Errorf("SSH alias is no longer configured")
			} else if sshPath, err := sshdiag.FindOpenSSH("ssh"); err != nil {
				launchErr = fmt.Errorf("Windows OpenSSH Client is not installed: %w", err)
			} else {
				// Refresh the account-scoped short-lived certificate first, then
				// make exactly one SSH connection attempt. No resume API call is sent.
				launchErr = a.e.RefreshSSHCertificate(mid)
				if launchErr == nil {
					launchErr = exec.Command("cmd.exe", "/c", "start", "", sshPath, alias).Start()
				}
			}
			success := launchErr == nil
			detail := "ssh " + alias
			status := "OK"
			if launchErr != nil {
				status = "ERR"
				detail = launchErr.Error()
			}
			_ = a.e.MarkSSHReconnectLaunched(mid, success, detail)
			msg := "COOLDOWN_SSH|" + mid + "|" + status + "|" + detail
			select {
			case a.uiMsg <- msg:
			default:
			}
		}()
	}
}

func (a *UI) cooldownManager(s core.State, x, y, w int) {
	p := a.palette
	a.panel(x, y, w, 105)
	a.glyphCentered(x+10, y+9, 38, 26, 25, 0xE787, p.accent)
	a.text(x+57, y+9, w-72, 26, 18, true, p.fg, "Provider runtime cooldowns")
	a.text(x+57, y+39, w-72, 56, 12, false, p.muted, "Cooldown expiry comes from InstaBox (cooldownUntil or a machine_cooldown retry-after response). The 120-minute figure is an initial Free-plan run cap, not a fixed timer; provider limits can grow with actual use up to 480 minutes.")
	y += 117
	a.roundBox(x, y, w, 57, 8, p.panel, p.edge)
	a.glyphCentered(x+8, y+5, 30, 48, 20, 0xE946, p.amber)
	a.text(x+44, y+5, w-56, 48, 11, false, p.amber, "Compliance: no automatic resume API calls or repeated pause/resume cycles are issued to reset max runtime. Auto-connect is a one-shot SSH connection requested by you and launched only after the provider-reported cooldown ends.")
	y += 69
	var machines []core.Machine
	for _, m := range s.Machines {
		if !m.Demo {
			machines = append(machines, m)
		}
	}
	if len(machines) == 0 {
		a.panel(x, y, w, 94)
		a.text(x+14, y+12, w-28, 25, 16, true, p.fg, "No connected VPS machines")
		a.text(x+14, y+42, w-28, 40, 12, false, p.muted, "Connect an InstaBox workspace to monitor provider runtime cooldowns.")
		return
	}
	start := min(a.scroll/116, max(0, len(machines)-1))
	for _, m := range machines[start:] {
		if y+110 > a.h-34 {
			break
		}
		active := m.CooldownUntil.After(time.Now().UTC())
		cardH := 116
		a.panel(x, y, w, cardH)
		a.text(x+13, y+5, w/3, 25, 15, true, p.fg, m.Name)
		a.text(x+w/3, y+5, w/3, 25, 11, false, p.muted, core.AccountName(s, m.Account)+" · "+m.State)
		if m.MaxRunMinutes > 0 {
			a.text(x+13, y+32, w-26, 20, 11, false, p.muted, fmt.Sprintf("Provider-reported max run: %d minutes", m.MaxRunMinutes))
		} else {
			a.text(x+13, y+32, w-26, 20, 11, false, p.muted, "Provider max-run allowance: not exposed in the current inventory response")
		}
		if active {
			line := "COOLDOWN ACTIVE · " + core.CooldownRemaining(time.Until(m.CooldownUntil)) + " remaining · Ends " + m.CooldownUntil.Local().Format("15:04:05 MST")
			a.text(x+13, y+54, w-26, 22, 12, true, p.amber, line)
		} else if !m.CooldownUntil.IsZero() {
			a.text(x+13, y+56, w-26, 21, 12, true, p.green, "Cooldown ended · "+m.CooldownUntil.Local().Format("15:04:05 MST"))
		} else {
			a.text(x+13, y+57, w-26, 20, 11, false, p.muted, "No active provider cooldown reported for this VPS.")
		}
		if m.AutoReconnectSSH {
			a.button(x+w-202, y+78, 188, 29, "Cancel auto-connect", false, func() {
				a.result(a.e.SetAutoReconnectSSH(m.ID, false), "Queued/armed one-shot SSH reconnect cancelled")
			})
		} else if m.SSHAlias != "" && active {
			a.button(x+w-230, y+78, 216, 29, "Auto-connect SSH when ready", true, func() {
				a.ask("Queue one SSH connection attempt for "+m.Name+" after the provider-reported cooldown expires? The app will wait for cooldownUntil, refresh this workspace's SSH certificate and open ssh "+m.SSHAlias+" once. It will not call the resume API or retry in a loop.", func() {
					a.result(a.e.SetAutoReconnectSSH(m.ID, true), "One-shot SSH reconnect queued until cooldown ends")
				})
			})
		} else if m.SSHAlias != "" && !active {
			if !m.CooldownUntil.IsZero() {
				a.button(x+w-170, y+78, 156, 29, "Open SSH terminal", false, func() {
					sshPath, err := sshdiag.FindOpenSSH("ssh")
					if err != nil {
						a.notice = "Windows OpenSSH Client is not installed"
						return
					}
					if err := exec.Command("cmd.exe", "/c", "start", "", sshPath, m.SSHAlias).Start(); err != nil {
						a.notice = err.Error()
					} else {
						a.notice = "Opened ssh " + m.SSHAlias
					}
				})
			}
			armX := x + w - 390
			if !m.CooldownUntil.IsZero() {
				armX = x + w - 390
			} else {
				armX = x + w - 230
			}
			armW := 216
			if !m.CooldownUntil.IsZero() {
				armW = 208
			}
			a.button(armX, y+78, armW, 29, "Arm next cooldown", false, func() {
				a.ask("Arm one SSH connection attempt for "+m.Name+" after its next provider-enforced maximum-runtime cooldown? The app will wait for the provider's cooldownUntil, then refresh the certificate and open ssh "+m.SSHAlias+" once. It will not call the resume API or retry in a loop.", func() {
					a.result(a.e.SetAutoReconnectSSH(m.ID, true), "One-shot SSH auto-connect armed for the next provider cooldown")
				})
			})
		} else {
			a.text(x+13, y+79, w-26, 24, 11, false, p.muted, "Create an SSH alias to enable one-shot automatic reconnect after cooldown.")
		}
		y += cardH + 10
	}
}

func (a *UI) metrics(s core.State, x, y, w int) {
	p := a.palette
	m, ok := core.Find(s, a.selected)
	if !ok || m.Demo {
		a.panel(x, y, w, 92)
		a.text(x+16, y+12, w-32, 62, 15, false, p.muted, "Select a real VPS from VPS management to inspect provider-reported CPU, memory, network and disk I/O metrics.")
		return
	}
	a.panel(x, y, w, 100)
	a.text(x+14, y+7, w-28, 24, 17, true, p.fg, m.Name+" · Provider metrics")
	a.text(x+14, y+34, w-28, 22, 12, false, p.muted, "Account: "+core.AccountName(s, m.Account)+" · Provider ID: "+m.ProviderID+" · State: "+m.State)
	a.button(x+14, y+61, 116, 30, "Last 15 min", a.metricsSince == 15*time.Minute, func() { a.loadMetrics(m.ID, 15*time.Minute) })
	a.button(x+138, y+61, 116, 30, "Last 1 hour", a.metricsSince == time.Hour, func() { a.loadMetrics(m.ID, time.Hour) })
	a.button(x+262, y+61, 116, 30, "Last 24 hours", a.metricsSince == 24*time.Hour, func() { a.loadMetrics(m.ID, 24*time.Hour) })
	a.button(x+w-140, y+61, 126, 30, "Refresh metrics", false, func() { a.loadMetrics(m.ID, a.metricsSince) })
	y += 112
	if a.metricsBusy {
		a.panel(x, y, w, 70)
		a.text(x+14, y+10, w-28, 48, 14, false, p.accent, "Retrieving provider metrics using the owning workspace API key…")
		return
	}
	if a.metricsError != "" {
		a.panel(x, y, w, 80)
		a.text(x+14, y+10, w-28, 58, 12, false, p.red, a.metricsError)
		return
	}
	if a.metricsRaw == "" || a.metricsMachine != m.ID {
		a.panel(x, y, w, 82)
		a.text(x+14, y+10, w-28, 25, 15, true, p.fg, "No metrics loaded yet")
		a.text(x+14, y+40, w-28, 32, 12, false, p.muted, "Choose a time range and refresh. InstaBox metrics are provider-reported; checking a paused machine does not wake it.")
		return
	}
	var decoded any
	decoder := json.NewDecoder(strings.NewReader(a.metricsRaw))
	decoder.UseNumber()
	if err := decoder.Decode(&decoded); err != nil {
		a.panel(x, y, w, 70)
		a.text(x+14, y+10, w-28, 50, 12, false, p.red, "Could not parse provider metrics response: "+err.Error())
		return
	}
	if obj, ok := decoded.(map[string]any); ok {
		for _, key := range []string{"samples", "metrics", "data", "items"} {
			if arr, ok := obj[key].([]any); ok {
				a.panel(x, y, w, 34)
				a.text(x+12, y, w-24, 34, 12, false, p.muted, fmt.Sprintf("Provider samples returned: %d", len(arr)))
				y += 42
				break
			}
		}
	}
	lines := make([]metricLine, 0, 20)
	flattenMetricValue(decoded, "", &lines, 0)
	if len(lines) == 0 {
		a.panel(x, y, w, 72)
		a.text(x+14, y+10, w-28, 50, 12, false, p.muted, "The provider returned a valid metrics response, but no numeric metric fields were recognized. The raw response is retained for diagnostics.")
		y += 80
	} else {
		a.text(x, y, w, 26, 16, true, p.fg, "Latest provider sample")
		y += 30
		for i, line := range lines {
			if y+34 > a.h-34 {
				break
			}
			col := p.panel
			if i%2 == 1 {
				col = p.side
			}
			a.roundBox(x, y, w, 31, 5, col, p.edge)
			a.text(x+10, y, w*2/3-15, 31, 11, false, p.muted, line.Label)
			a.text(x+w*2/3, y, w/3-10, 31, 12, true, p.fg, line.Value)
			y += 35
		}
	}
	if y+42 < a.h-34 {
		a.text(x, y, w, 36, 10, false, p.muted, "Provider metrics are telemetry, not billing totals. Network charts exclude gateway traffic where specified by InstaBox.")
	}
}

func (a *UI) tasks(s core.State, x, y, w int) {
	p := a.palette
	a.text(x, y, w, 28, 13, false, p.muted, "One-time, daily and weekly pause/resume schedules. Missed runs are skipped; live actions use the verified provider operation queue.")
	y += 35
	pauseLabel := "Global automation: ACTIVE"
	if s.AutomationPaused {
		pauseLabel = "Global automation: PAUSED"
	}
	a.button(x, y, 220, 34, pauseLabel, s.AutomationPaused, func() {
		next := !s.AutomationPaused
		if err := a.e.SetAutomationPaused(next); err != nil {
			a.notice = err.Error()
		} else if next {
			a.notice = "All scheduled automation paused. Existing VPS states are unchanged."
		} else {
			a.notice = "Automation resumed. Overdue schedules will be revalidated and missed runs skipped."
		}
	})
	a.text(x+232, y, w-232, 34, 11, false, p.muted, "Live lifecycle controls are enabled on startup. Only saved schedules run at their configured times; pausing automation does not pause running VPSs.")
	y += 44
	if m, ok := core.Find(s, a.selected); ok && m.Demo == !a.live && !m.Uncertain {
		panelH := 172
		compact := w < 900
		if compact {
			panelH = 210
		}
		a.panel(x, y, w, panelH)
		a.text(x+14, y+7, w-28, 24, 16, true, p.fg, "Create a schedule · "+m.Name)
		if compact {
			a.input(x+14, y+35, 100, "LOCAL TIME", a.scheduleTime, "scheduleTime")
			a.input(x+128, y+35, 160, "IANA TIME ZONE", a.scheduleZone, "scheduleZone")
			a.input(x+302, y+35, 160, "WEEKDAYS", a.scheduleDays, "scheduleDays")
		} else {
			a.input(x+14, y+35, 112, "LOCAL TIME HH:MM", a.scheduleTime, "scheduleTime")
			a.input(x+140, y+35, 210, "IANA TIME ZONE", a.scheduleZone, "scheduleZone")
			a.input(x+364, y+35, 190, "WEEKDAYS (WEEKLY)", a.scheduleDays, "scheduleDays")
		}
		schedule := func(action, recurrence string, days []time.Weekday) {
			title := recurrence + " " + strings.ToLower(action)
			preview, previewErr := a.e.PreviewSchedule(m.ID, action, recurrence, a.scheduleZone, a.scheduleTime, days, time.Now().UTC())
			if previewErr != nil {
				a.notice = "Schedule preview failed: " + previewErr.Error()
				return
			}
			if !preview.Eligible {
				a.notice = "Schedule blocked by current safety checks: " + strings.Join(preview.Reasons, " · ")
				return
			}
			prompt := fmt.Sprintf("Preview: %s · %s · %s · Next run %s. Create this recurring schedule? Provider runtime and idle limits still apply.", preview.Workspace, preview.MachineName, preview.Action, preview.NextRun.Local().Format("2006-01-02 15:04:05 MST"))
			if recurrence == "WEEKLY" {
				prompt += " · Days: " + a.scheduleDays
			}
			a.ask(prompt, func() {
				a.result(a.e.ScheduleRecurring(m.ID, action, recurrence, a.scheduleZone, a.scheduleTime, days), title+" schedule created")
			})
		}
		a.button(x+14, y+111, 148, 34, "Pause in 1 minute", false, func() {
			at := time.Now().Add(time.Minute)
			preview, err := a.e.PreviewOneTimeSchedule(m.ID, "Pause", at, time.Now())
			if err != nil {
				a.notice = err.Error()
				return
			}
			if !preview.Eligible {
				a.notice = "Preview blocked: " + strings.Join(preview.Reasons, " · ")
				return
			}
			a.ask("Preview: pause "+m.Name+" at "+at.Local().Format("15:04:05 MST")+". Create this one-time schedule?", func() { a.result(a.e.Schedule(m.ID, "Pause", at), "One-time pause scheduled") })
		})
		a.button(x+170, y+111, 148, 34, "Resume in 1 minute", false, func() {
			at := time.Now().Add(time.Minute)
			preview, err := a.e.PreviewOneTimeSchedule(m.ID, "Resume", at, time.Now())
			if err != nil {
				a.notice = err.Error()
				return
			}
			if !preview.Eligible {
				a.notice = "Preview blocked: " + strings.Join(preview.Reasons, " · ")
				return
			}
			a.ask("Preview: resume "+m.Name+" at "+at.Local().Format("15:04:05 MST")+". Create this one-time schedule?", func() { a.result(a.e.Schedule(m.ID, "Resume", at), "One-time resume scheduled") })
		})
		if compact {
			bw := min(148, (w-44)/3)
			gap := 8
			a.button(x+14, y+111, bw, 34, "Daily pause", true, func() { schedule("Pause", "DAILY", nil) })
			a.button(x+14+bw+gap, y+111, bw, 34, "Daily resume", true, func() { schedule("Resume", "DAILY", nil) })
			a.button(x+14+2*(bw+gap), y+111, bw, 34, "Weekly pause", false, func() {
				days, err := core.ParseWeekdays(a.scheduleDays)
				if err != nil {
					a.notice = err.Error()
					return
				}
				schedule("Pause", "WEEKLY", days)
			})
			a.button(x+14, y+151, bw, 34, "Weekly resume", false, func() {
				days, err := core.ParseWeekdays(a.scheduleDays)
				if err != nil {
					a.notice = err.Error()
					return
				}
				schedule("Resume", "WEEKLY", days)
			})
			a.text(x+28+bw, y+151, w-42-bw, 34, 10, false, p.amber, "Operational schedules only. Never bypass provider idle suspension or runtime limits.")
		} else {
			a.button(x+326, y+111, 136, 34, "Daily pause", true, func() { schedule("Pause", "DAILY", nil) })
			a.button(x+470, y+111, 136, 34, "Daily resume", true, func() { schedule("Resume", "DAILY", nil) })
			a.button(x+614, y+111, 136, 34, "Weekly pause", false, func() {
				days, err := core.ParseWeekdays(a.scheduleDays)
				if err != nil {
					a.notice = err.Error()
					return
				}
				schedule("Pause", "WEEKLY", days)
			})
			a.button(x+758, y+111, 136, 34, "Weekly resume", false, func() {
				days, err := core.ParseWeekdays(a.scheduleDays)
				if err != nil {
					a.notice = err.Error()
					return
				}
				schedule("Resume", "WEEKLY", days)
			})
			a.text(x+14, y+149, w-28, 18, 10, false, p.amber, "Operational scheduling only · Never use recurring actions to bypass idle suspension or maximum-runtime limits.")
		}
		y += panelH + 12
	} else {
		a.panel(x, y, w, 60)
		a.text(x+14, y+10, w-28, 42, 13, false, p.muted, "Select a real VPS from VPS management to create schedules. Connect and synchronize its workspace first.")
		y += 70
	}
	if len(s.Tasks) == 0 {
		a.panel(x, y, w, 76)
		a.text(x+14, y+9, w-28, 25, 15, true, p.fg, "No scheduled tasks")
		a.text(x+14, y+38, w-28, 30, 12, false, p.muted, "Create a one-time, daily or weekly schedule for a selected provider-backed VPS.")
		return
	}
	start := min(a.scroll/52, max(0, len(s.Tasks)-1))
	for _, t := range s.Tasks[start:] {
		if y+50 > a.h-34 {
			break
		}
		t := t
		a.panel(x, y, w, 48)
		m, _ := core.Find(s, t.Machine)
		name := m.Name
		if name == "" {
			name = t.Machine
		}
		recurrence := t.Recurrence
		if recurrence == "" {
			recurrence = "ONCE"
		}
		detail := recurrence + " · " + t.At.Local().Format("2006-01-02 15:04")
		if recurrence == "DAILY" || recurrence == "WEEKLY" {
			detail = recurrence + " · " + t.LocalTime + " " + t.TimeZone + " · Next: " + t.At.Local().Format("2006-01-02 15:04")
		}
		if recurrence == "WEEKLY" {
			detail += " · " + core.FormatWeekdays(t.Weekdays)
		}
		if t.Runs > 0 {
			detail += fmt.Sprintf(" · Runs: %d", t.Runs)
		}
		a.text(x+12, y, w/4, 48, 12, true, p.fg, name+" / "+t.Action)
		a.text(x+w/4, y, w/2, 48, 11, false, p.muted, detail)
		label := "ACTIVE"
		if !t.Enabled {
			label = "COMPLETED / CANCELLED"
		}
		a.text(x+w-270, y, 160, 48, 10, false, p.accent, label)
		if t.Enabled {
			a.button(x+w-96, y+8, 84, 32, "Cancel", false, func() { a.result(a.e.Cancel(t.ID), "Schedule cancelled") })
		}
		y += 52
	}
}

func (a *UI) operations(s core.State, x, y, w int) {
	p := a.palette
	a.text(x, y, w, 34, 13, false, p.muted, "Every live pause/resume is persisted before submission. Interrupted requests are reconciled read-only; uncertain requests are never replayed automatically.")
	y += 42
	if len(s.Operations) == 0 {
		a.panel(x, y, w, 76)
		a.text(x+16, y+8, w-32, 60, 15, false, p.muted, "No lifecycle operations yet. Select a live VPS and choose Pause or Resume to create an operation.")
		return
	}
	ops := append([]core.Operation(nil), s.Operations...)
	sort.Slice(ops, func(i, j int) bool { return ops[i].UpdatedAt.After(ops[j].UpdatedAt) })
	start := min(a.scroll/88, max(0, len(ops)-1))
	for _, op := range ops[start:] {
		if y+82 > a.h-34 {
			break
		}
		op := op
		a.panel(x, y, w, 78)
		m, _ := core.Find(s, op.MachineID)
		name := m.Name
		if name == "" {
			name = op.ProviderMachineID
		}
		a.text(x+12, y+4, w/3, 23, 14, true, p.fg, name+" · "+op.Action)
		color := p.accent
		if op.State == "SUCCEEDED" {
			color = p.green
		}
		if op.State == "FAILED" || op.State == "TIMED_OUT" || op.State == "RECONCILIATION_REQUIRED" || op.State == "INTERRUPTED" {
			color = p.amber
		}
		a.text(x+w/3, y+4, w/3, 23, 12, true, color, op.State)
		a.text(x+12, y+29, w-24, 20, 10, false, p.muted, "Provider ID: "+func() string {
			if op.ProviderID == "" {
				return "not yet received"
			}
			return op.ProviderID
		}()+" · "+op.UpdatedAt.Local().Format("2006-01-02 15:04:05"))
		if op.Error != "" {
			a.text(x+12, y+49, w-220, 24, 10, false, p.amber, op.Error)
		}
		if op.State == "INTERRUPTED" || op.State == "RECONCILIATION_REQUIRED" || op.State == "TIMED_OUT" || op.State == "WAITING_FOR_PROVIDER" || op.State == "RECONCILING" {
			buttonW := 132
			if op.ProviderID == "" && (op.State == "INTERRUPTED" || op.State == "RECONCILIATION_REQUIRED") {
				buttonW = 112
			}
			a.button(x+w-buttonW-12, y+42, buttonW, 30, "Check status", false, func() {
				a.result(a.e.ReconcileOperation(op.ID), "Read-only provider reconciliation started. No pause/resume request will be replayed.")
			})
			if op.ProviderID == "" && (op.State == "INTERRUPTED" || op.State == "RECONCILIATION_REQUIRED") {
				a.button(x+w-252, y+42, 126, 30, "Close as not applied", false, func() {
					a.ask("This will make a fresh provider machine read. The operation can only be closed as NOT APPLIED if the VPS still has the original state and the provider exposes no active operation ID. No lifecycle request will be sent.", func() {
						a.result(a.e.ResolveOperation(op.ID, "NOT_APPLIED"), "Ambiguous operation closed after provider verification. You may create a new action separately.")
					})
				})
			}
		}
		y += 84
	}
}
func (a *UI) events(s core.State, x, y, w int) {
	p := a.palette
	a.text(x, y, w, 30, 14, false, p.muted, "Persistent activity and audit events · latest first")
	a.input(x, y+30, w/2, "FILTER BY VPS, ACCOUNT, ACTION OR RESULT", a.query, "search")
	a.button(x+w/2+10, y+56, 105, 30, "Clear filter", false, func() { a.query = "" })
	y += 98
	filtered := make([]core.Event, 0, len(s.Events))
	for _, ev := range s.Events {
		if strings.Contains(strings.ToLower(ev.Machine+" "+ev.Action+" "+ev.Result), strings.ToLower(a.query)) {
			filtered = append(filtered, ev)
		}
	}
	start := min(a.scroll/42, max(0, len(filtered)-1))
	for i := len(filtered) - 1 - start; i >= 0; i-- {
		if y+40 > a.h-34 {
			break
		}
		ev := filtered[i]
		a.panel(x, y, w, 40)
		a.text(x+10, y, w/4, 40, 11, false, p.muted, ev.At.Local().Format("01/02 15:04:05"))
		a.text(x+w/4, y, w/3, 40, 12, true, p.fg, ev.Machine+" / "+ev.Action)
		color := p.green
		if strings.Contains(ev.Result, "FAILED") || strings.Contains(ev.Result, "ERROR") {
			color = p.red
		}
		if strings.Contains(ev.Result, "QUEUED") || strings.Contains(ev.Result, "UNCERTAIN") {
			color = p.amber
		}
		a.text(x+w*7/12, y, w*5/12-10, 40, 11, false, color, ev.Result)
		y += 42
	}
}
func (a *UI) reports(s core.State, x, y, w int) {
	p := a.palette
	now := time.Now()
	a.button(x, y, 210, 36, "Export 30-day CSV", true, func() {
		path := filepath.Join(a.dir, "runtime-"+time.Now().Format("20060102-150405")+".csv")
		f, err := os.Create(path)
		if err == nil {
			err = a.e.Export(f, now.Add(-30*24*time.Hour), now)
			ce := f.Close()
			if err == nil {
				err = ce
			}
		}
		a.result(err, "Exported CSV: "+path)
	})
	a.button(x+222, y, 180, 36, "Export lifetime CSV", false, func() {
		path := filepath.Join(a.dir, "runtime-lifetime-"+time.Now().Format("20060102-150405")+".csv")
		f, err := os.Create(path)
		if err == nil {
			err = a.e.Export(f, time.Time{}, now)
			ce := f.Close()
			if err == nil {
				err = ce
			}
		}
		a.result(err, "Exported CSV: "+path)
	})
	a.text(x+420, y, w-420, 36, 11, false, p.muted, "Tracked runtime only; not InstaBox billed usage.")
	y += 52
	cols := []string{"Machine", "Today", "24 hours", "7 days", "30 days", "Lifetime"}
	cw := w / 6
	for i, c := range cols {
		a.text(x+i*cw+5, y, cw-10, 28, 11, true, p.muted, c)
	}
	y += 30
	ms := core.Filter(s, "", "ALL", a.live)
	start := min(a.scroll/38, max(0, len(ms)-1))
	for _, m := range ms[start:] {
		if y+36 > a.h-34 {
			break
		}
		a.panel(x, y, w, 36)
		a.text(x+5, y, cw-10, 36, 12, true, p.fg, m.Name)
		for i, t := range []time.Time{core.Today(now), now.Add(-24 * time.Hour), now.Add(-7 * 24 * time.Hour), now.Add(-30 * 24 * time.Hour), time.Time{}} {
			a.text(x+(i+1)*cw+5, y, cw-10, 36, 11, false, p.fg, core.Duration(a.e.RuntimeTotal(m.ID, t, now)))
		}
		y += 38
	}
}
func (a *UI) exportFullBackup() {
	pass, confirm := a.backupPassphrase, a.backupPassphraseConfirm
	a.backupPassphrase, a.backupPassphraseConfirm, a.focus = "", "", ""
	if err := portable.ValidatePassphrase(pass); err != nil {
		a.result(err, "")
		return
	}
	if pass != confirm {
		a.result(fmt.Errorf("backup passphrases do not match"), "")
		return
	}
	path := choosePortableBackupFile(a.hwnd, a.dir, true)
	if path == "" {
		return
	}
	snapshot, err := a.e.ExportPortableSnapshot()
	if err != nil {
		a.result(err, "")
		return
	}
	bundle := portable.Bundle{Format: portable.Format, Schema: portable.Schema, AppVersion: core.Version, CreatedAt: time.Now().UTC(), Snapshot: snapshot, UI: portable.UISettings{Scale: a.userScale, NotificationsEnabled: a.notificationsEnabled, StartupEnabled: a.startAtLogin, StartMinimized: a.startMinimizedAtLogin}}
	if err = portable.WriteFile(path, bundle, pass); err != nil {
		a.result(err, "")
		return
	}
	_, summary, err := portable.InspectFile(path, pass)
	if err != nil {
		a.result(fmt.Errorf("backup was written but final verification failed: %w", err), "Do not rely on this file until it verifies.")
		return
	}
	message := fmt.Sprintf("Encrypted backup created and reopened successfully. Version %s · %d accounts · %d VPS · %d SSH identities · %d schedules · %d operations · %s", summary.AppVersion, summary.AccountCount, summary.MachineCount, summary.SSHIdentityCount, summary.ScheduleCount, summary.OperationCount, summary.CreatedAt.Local().Format("2006-01-02 15:04:05 MST"))
	a.result(nil, message+" · "+path)
}

func (a *UI) importFullBackup() {
	pass := a.backupPassphrase
	a.backupPassphrase, a.backupPassphraseConfirm, a.focus = "", "", ""
	if err := portable.ValidatePassphrase(pass); err != nil {
		a.result(err, "")
		return
	}
	path := choosePortableBackupFile(a.hwnd, a.dir, false)
	if path == "" {
		return
	}
	bundle, summary, err := portable.InspectFile(path, pass)
	if err != nil {
		a.result(err, "")
		return
	}
	preview := fmt.Sprintf("RESTORE PREVIEW\nBackup version: %s · schema %d\nCreated: %s\nAccounts: %d\nVPS records: %d\nSSH identities: %d\nSchedules: %d\nOperations: %d\nFile size: %.1f KB\n\nThe backup authentication tag and required account/SSH secrets have been verified. Import will mark provider states uncertain. Live lifecycle controls remain enabled, but no pending or interrupted operation will be replayed.", summary.AppVersion, summary.Schema, summary.CreatedAt.Local().Format("2006-01-02 15:04:05 MST"), summary.AccountCount, summary.MachineCount, summary.SSHIdentityCount, summary.ScheduleCount, summary.OperationCount, float64(summary.SizeBytes)/1024)
	a.ask(preview+"\n\nProceed? A full encrypted safety backup of the current accounts/secrets and a SQLite safety copy must be created before import.", func() {
		// Export a full safety snapshot first; if current credentials/SSH material are incomplete, abort rather than make rollback impossible.
		safetySnapshot, safetyErr := a.e.ExportPortableSnapshot()
		if safetyErr != nil {
			a.result(fmt.Errorf("could not create a complete safety snapshot; import cancelled: %w", safetyErr), "")
			return
		}
		stamp := time.Now().Format("20060102-150405")
		safetyFull := filepath.Join(a.dir, "pre-migration-import-"+stamp+".ibccbackup")
		safetyBundle := portable.Bundle{Format: portable.Format, Schema: portable.Schema, AppVersion: core.Version, CreatedAt: time.Now().UTC(), Snapshot: safetySnapshot, UI: portable.UISettings{Scale: a.userScale, NotificationsEnabled: a.notificationsEnabled, StartupEnabled: a.startAtLogin, StartMinimized: a.startMinimizedAtLogin}}
		if safetyErr = portable.WriteFile(safetyFull, safetyBundle, pass); safetyErr != nil {
			a.result(fmt.Errorf("could not create encrypted safety backup; import cancelled: %w", safetyErr), "")
			return
		}
		if _, _, safetyErr = portable.InspectFile(safetyFull, pass); safetyErr != nil {
			a.result(fmt.Errorf("safety backup failed verification; import cancelled: %w", safetyErr), "")
			return
		}
		safetyDB := filepath.Join(a.dir, "pre-migration-import-"+stamp+".sqlite3")
		if safetyErr = a.e.Backup(safetyDB); safetyErr != nil {
			a.result(fmt.Errorf("could not create SQLite safety backup; import cancelled: %w", safetyErr), "Encrypted safety backup retained: "+safetyFull)
			return
		}
		if err := a.e.RestorePortableSnapshot(bundle.Snapshot); err != nil {
			a.result(fmt.Errorf("migration restore failed; current state was rolled back where possible: %w", err), "Safety backups: "+safetyFull+" and "+safetyDB)
			return
		}
		a.userScale = bundle.UI.Scale
		a.updateScale()
		if err := a.saveUIScale(); err != nil {
			a.notice = "Migration restored, but UI scale could not be saved: " + err.Error()
		}
		a.notificationsEnabled = bundle.UI.NotificationsEnabled
		if err := a.saveNotificationSetting(); err != nil {
			a.notice = "Migration restored, but notification preference could not be saved: " + err.Error()
		}
		if err := a.applyStartupSetting(bundle.UI.StartupEnabled, bundle.UI.StartMinimized); err != nil {
			a.notice = "Migration restored, but Windows startup preference could not be applied: " + err.Error()
		}
		a.liveActionsEnabled = true
		a.e.SetLiveWritesEnabled(true)
		a.selected, a.query, a.selectedAccount, a.key, a.name = "", "", "", "", ""
		a.selectedIDs = map[string]bool{}
		a.clearFonts()
		machines := append([]core.Machine(nil), bundle.Snapshot.State.Machines...)
		enabled := map[string]bool{}
		for _, account := range bundle.Snapshot.State.Accounts {
			enabled[account.ID] = account.Enabled
		}
		aliases := 0
		for _, m := range machines {
			if m.SSHAlias != "" && enabled[m.Account] {
				aliases++
			}
		}
		if aliases == 0 {
			a.notice = "Migration restored and verified. Provider states will be synchronized. Full safety backup: " + safetyFull
			return
		}
		a.notice = fmt.Sprintf("Migration restored. Rebuilding %d enabled SSH aliases and refreshing short-lived certificates…", aliases)
		go func() {
			refreshed, failed := 0, 0
			var firstErr string
			for _, m := range machines {
				if m.SSHAlias == "" || !enabled[m.Account] {
					continue
				}
				if err := a.e.GenerateSSHConfig(m.ID, m.SSHAlias, a.sshConfigPath); err != nil {
					failed++
					if firstErr == "" {
						firstErr = m.Name + ": " + err.Error()
					}
				} else {
					refreshed++
				}
				time.Sleep(250 * time.Millisecond)
			}
			a.uiMsg <- fmt.Sprintf("MIGRATION_SSH|%d|%d|%s", refreshed, failed, firstErr)
		}()
	})
}

func (a *UI) settings(s core.State, x, y, w int) {
	p := a.palette
	y -= a.scroll
	a.text(x, y, w, 32, 18, true, p.fg, "Appearance")
	a.button(x, y+42, 130, 38, "Dark mode", !s.Light, func() { a.result(a.e.SetLight(false), "Theme saved") })
	a.button(x+145, y+42, 130, 38, "Light mode", s.Light, func() { a.result(a.e.SetLight(true), "Theme saved") })
	y += 96
	a.text(x, y, w, 28, 18, true, p.fg, "Live lifecycle controls")
	a.statusPill(x, y+34, 174, 30, "ENABLED ON STARTUP", p.green)
	a.text(x+190, y+32, w-190, 38, 11, false, p.muted, "Pause/resume controls are available every session and after restore. Manual actions still require confirmation; interrupted operations are reconciled read-only and never replayed automatically.")
	y += 86
	a.text(x, y, w, 28, 18, true, p.fg, "Display scaling")
	windowsPercent := int(math.Round(float64(a.dpi) / 96.0 * 100))
	uiPercent := int(math.Round(a.userScale * 100))
	a.text(x, y+28, w, 22, 12, false, p.muted, fmt.Sprintf("Windows display scaling: %d%% · Application scale: %d%% · Effective: %d%%", windowsPercent, uiPercent, int(math.Round(a.scale*100))))
	for i, pct := range []int{80, 90, 100, 110, 125, 150} {
		pct := pct
		bw := min(82, max(62, (w-50)/6))
		a.button(x+i*(bw+8), y+55, bw, 34, fmt.Sprintf("%d%%", pct), uiPercent == pct, func() {
			a.userScale = float64(pct) / 100.0
			a.updateScale()
			if err := a.saveUIScale(); err != nil {
				a.notice = "Display scale changed, but could not save preference: " + err.Error()
			} else {
				a.notice = fmt.Sprintf("Application scale set to %d%%. Windows display scaling is detected automatically.", pct)
			}
			a.clearFonts()
		})
	}
	y += 108
	a.text(x, y, w, 32, 18, true, p.fg, "Monitoring")
	a.text(x, y+31, w, 24, 12, false, p.muted, fmt.Sprintf("Current inventory interval: %d seconds · configurable 5–120 seconds · adaptive failure backoff up to 120 seconds", s.Poll))
	for i, n := range []int{5, 15, 30, 60, 120} {
		n := n
		a.button(x+i*110, y+60, 100, 38, fmt.Sprintf("%d sec", n), s.Poll == n, func() { a.result(a.e.SetPoll(n), "Polling interval saved") })
	}
	y += 126
	a.text(x, y, w, 32, 18, true, p.fg, "Local data and database-only backup")
	a.text(x, y+32, w, 25, 12, false, p.muted, a.dir)
	a.button(x, y+65, 180, 38, "Open data folder", false, func() { call(syscall.NewLazyDLL("shell32.dll"), "ShellExecuteW", a.hwnd, W("open"), W(a.dir), 0, 0, 1) })
	if bs, ok := any(a.e).(interface{ Backup(string) error }); ok {
		a.button(x+192, y+65, 180, 38, "Create database-only backup", true, func() {
			path := filepath.Join(a.dir, "backup-"+time.Now().Format("20060102-150405")+".sqlite3")
			a.result(bs.Backup(path), "Database backup created: "+path)
		})
	}
	a.button(x+384, y+65, 180, 38, "Restore database-only backup", false, func() {
		path := chooseSQLiteFile(a.hwnd, a.dir)
		if path == "" {
			return
		}
		a.ask("Restore from "+path+"? This replaces the current local database. A safety backup of the current database will be created first. Pending operations must be reconciled. This database-only backup does not contain API keys; use Full migration backup to move accounts and SSH credentials to a new Windows installation.", func() {
			safety := filepath.Join(a.dir, "pre-restore-"+time.Now().Format("20060102-150405")+".sqlite3")
			if err := a.e.Backup(safety); err != nil {
				a.result(err, "Could not create safety backup; restore cancelled.")
				return
			}
			err := a.e.Restore(path)
			a.result(err, "Database restored. Safety backup: "+safety+". Live provider states will be reconciled before further actions.")
			if err == nil {
				a.selected = ""
				a.selectedIDs = map[string]bool{}
				a.query = ""
				a.liveActionsEnabled = true
				a.e.SetLiveWritesEnabled(true)
			}
		})
	})
	y += 122
	a.text(x, y, w, 32, 18, true, p.fg, "Full migration backup · encrypted portable file")
	a.text(x, y+30, w, 42, 12, false, p.muted, "Includes all accounts, API keys, real VPS settings, SSH aliases and private keys, schedules, runtime history, theme, display, notifications and Windows startup preferences. Short-lived SSH certificates are reissued after import.")
	colW := (w - 18) / 2
	a.input(x, y+78, colW, "Backup passphrase (12+ characters)", a.backupPassphrase, "backupPassphrase")
	a.input(x+colW+18, y+78, colW, "Confirm passphrase for export", a.backupPassphraseConfirm, "backupPassphraseConfirm")
	a.button(x, y+151, 210, 38, "Export full encrypted backup", true, func() { a.exportFullBackup() })
	a.button(x+222, y+151, 210, 38, "Import full encrypted backup", false, func() { a.importFullBackup() })
	a.text(x, y+196, w, 34, 11, false, p.amber, "Keep the backup file and passphrase separately. If you lose the passphrase, the encrypted backup cannot be recovered.")
	y += 246
	a.text(x, y, w, 32, 18, true, p.fg, "Notifications and background operation")
	label := "Notifications ON"
	if !a.notificationsEnabled {
		label = "Notifications OFF"
	}
	a.button(x, y+38, 170, 36, label, a.notificationsEnabled, func() {
		a.notificationsEnabled = !a.notificationsEnabled
		if a.notificationsEnabled {
			a.notice = "Desktop notifications enabled"
		} else {
			a.notice = "Desktop notifications disabled"
		}
		if err := a.saveNotificationSetting(); err != nil {
			a.notice = "Notification preference could not be saved: " + err.Error()
		}
	})
	a.text(x+185, y+38, w-185, 36, 12, false, p.muted, "Close hides the dashboard to the system tray; Exit from the tray menu stops monitoring.")
	y += 92
	a.text(x, y, w, 32, 18, true, p.fg, "Windows startup")
	runLabel := "Run at Windows startup: OFF"
	if a.startAtLogin {
		runLabel = "Run at Windows startup: ON"
	}
	a.button(x, y+38, 245, 38, runLabel, a.startAtLogin, func() {
		next := !a.startAtLogin
		if err := a.applyStartupSetting(next, a.startMinimizedAtLogin && next); err != nil {
			a.notice = "Could not update Windows startup: " + err.Error()
		} else if next {
			a.notice = "InstaBox Control Center will run when you sign in to Windows."
		} else {
			a.notice = "Automatic Windows startup disabled."
		}
	})
	minLabel := "Start minimized: OFF"
	if a.startMinimizedAtLogin {
		minLabel = "Start minimized: ON"
	}
	a.button(x+258, y+38, 220, 38, minLabel, a.startMinimizedAtLogin, func() {
		if !a.startAtLogin {
			a.notice = "Enable Run at Windows startup first."
			return
		}
		next := !a.startMinimizedAtLogin
		if err := a.applyStartupSetting(true, next); err != nil {
			a.notice = "Could not update startup behavior: " + err.Error()
		} else if next {
			a.notice = "The app will start minimized in the system tray when you sign in."
		} else {
			a.notice = "The app will open normally when you sign in to Windows."
		}
	})
	a.text(x, y+83, w, 34, 12, false, p.muted, "Uses the current Windows user's Startup registry entry; no administrator permission is required. Live lifecycle controls are enabled on every launch, but interrupted operations are only reconciled read-only. Keep the EXE at the same path or toggle startup off/on after moving it.")
	y += 130
	a.text(x, y, w, 32, 18, true, p.fg, "Notification rules and quiet hours")
	rules := s.Notifications
	col := (w - 18) / 2
	buttons := []struct {
		label   string
		enabled bool
		set     func(*core.NotificationRules)
	}{
		{"Cooldown start", rules.CooldownStart, func(r *core.NotificationRules) { r.CooldownStart = !r.CooldownStart }},
		{"Cooldown warning", rules.CooldownWarning, func(r *core.NotificationRules) { r.CooldownWarning = !r.CooldownWarning }},
		{"Cooldown end", rules.CooldownEnd, func(r *core.NotificationRules) { r.CooldownEnd = !r.CooldownEnd }},
		{"Operation success", rules.OperationSuccess, func(r *core.NotificationRules) { r.OperationSuccess = !r.OperationSuccess }},
		{"Operation failure", rules.OperationFailure, func(r *core.NotificationRules) { r.OperationFailure = !r.OperationFailure }},
		{"Account degraded", rules.AccountDegraded, func(r *core.NotificationRules) { r.AccountDegraded = !r.AccountDegraded }},
		{"SSH certificate expiry", rules.CertificateExpiry, func(r *core.NotificationRules) { r.CertificateExpiry = !r.CertificateExpiry }},
		{"Quiet hours", rules.QuietHoursEnabled, func(r *core.NotificationRules) { r.QuietHoursEnabled = !r.QuietHoursEnabled }},
	}
	for i, b := range buttons {
		xx, yy := x+(i%2)*(col+18), y+34+(i/2)*39
		b := b
		a.button(xx, yy, col, 32, b.label, b.enabled, func() {
			next := rules
			b.set(&next)
			a.result(a.e.SetNotificationRules(next), "Notification rule saved")
		})
	}
	y += 34 + ((len(buttons)+1)/2)*39 + 12
	if a.quietStart == "" {
		a.quietStart = rules.QuietStart
	}
	if a.quietEnd == "" {
		a.quietEnd = rules.QuietEnd
	}
	if a.quietZone == "" {
		a.quietZone = rules.TimeZone
	}
	if a.cooldownWarningMinutes == "" {
		a.cooldownWarningMinutes = strconv.Itoa(rules.WarningMinutes)
	}
	fieldW := (w - 36) / 4
	if w < 700 {
		fieldW = (w - 12) / 2
		a.input(x, y, fieldW, "QUIET START HH:MM", a.quietStart, "quietStart")
		a.input(x+fieldW+12, y, fieldW, "QUIET END HH:MM", a.quietEnd, "quietEnd")
		a.input(x, y+70, fieldW, "IANA TIME ZONE", a.quietZone, "quietZone")
		a.input(x+fieldW+12, y+70, fieldW, "WARNING MINUTES", a.cooldownWarningMinutes, "cooldownWarningMinutes")
	} else {
		a.input(x, y, fieldW, "QUIET START HH:MM", a.quietStart, "quietStart")
		a.input(x+fieldW+12, y, fieldW, "QUIET END HH:MM", a.quietEnd, "quietEnd")
		a.input(x+2*(fieldW+12), y, fieldW, "IANA TIME ZONE", a.quietZone, "quietZone")
		a.input(x+3*(fieldW+12), y, fieldW, "WARNING MINUTES", a.cooldownWarningMinutes, "cooldownWarningMinutes")
	}
	buttonY := y + 70
	if w < 700 {
		buttonY = y + 140
	}
	a.button(x, buttonY, 190, 34, "Save notification timing", false, func() {
		next := rules
		next.QuietStart = a.quietStart
		next.QuietEnd = a.quietEnd
		next.TimeZone = a.quietZone
		minutes, err := strconv.Atoi(strings.TrimSpace(a.cooldownWarningMinutes))
		if err != nil {
			a.notice = "Warning minutes must be a whole number."
			return
		}
		next.WarningMinutes = minutes
		a.result(a.e.SetNotificationRules(next), "Notification timing saved")
	})
	if w < 700 {
		y += 182
	} else {
		y += 112
	}
	a.text(x, y, w, 32, 18, true, p.fg, "Accessibility")
	hc := "Windows high-contrast mode: OFF"
	if a.highContrast {
		hc = "Windows high-contrast mode: ON"
	}
	a.text(x, y+34, w, 42, 12, false, p.muted, hc+" · Tab/Shift+Tab moves focus · Enter activates controls · Esc leaves text entry · Ctrl+F focuses search · F5 syncs enabled accounts")
	y += 76
	a.text(x, y, w, 32, 18, true, p.fg, "Security and runtime")
	a.text(x, y+34, w, 60, 12, false, p.muted, "API keys are stored in Windows Credential Manager and are not written to the SQLite database. Live lifecycle writes require explicit session-level enablement and per-operation confirmation. Runtime uses observation-bounded intervals and excludes unresolved monitoring gaps; no authoritative provider run-start timestamp is assumed.")
	a.text(x, y+108, w, 45, 12, false, p.amber, "Signed update manifests are verified with a pinned Ed25519 public key. Optional Windows service and authenticated Named Pipe IPC remain deferred from v1.0.0.")
}

func (a *UI) sshAliases(s core.State, x, y, w int) {
	p := a.palette
	a.panel(x, y, w, 92)
	a.glyphCentered(x+10, y+9, 42, 28, 28, 0xE756, p.accent)
	a.text(x+62, y+9, w-78, 28, 18, true, p.fg, "Connect with a short SSH name")
	a.text(x+62, y+39, w-78, 44, 12, false, p.muted, "Create aliases such as ssh myvps1. The app obtains short-lived certificates directly with the selected workspace API key; no global CLI login is used.")
	y += 105
	a.text(x, y, w, 20, 11, true, p.muted, "WINDOWS OPENSSH CONFIG")
	a.panel(x, y+23, w, 43)
	path := a.sshConfigPath
	if path == "" {
		path = "Could not determine %USERPROFILE%\\.ssh\\config"
	}
	a.text(x+12, y+23, w-220, 43, 11, false, p.fg, path)
	a.button(x+w-194, y+29, 180, 31, "Open .ssh folder", false, func() {
		if a.sshConfigPath == "" {
			return
		}
		_ = exec.Command("explorer.exe", filepath.Dir(a.sshConfigPath)).Start()
	})
	y += 78
	_, keygenErr := sshdiag.FindOpenSSH("ssh-keygen")
	if keygenErr != nil {
		a.roundBox(x, y, w, 48, 8, 0x3A2D1E, 0x76552C)
		a.glyphCentered(x+8, y, 28, 48, 18, 0xE7BA, p.amber)
		a.text(x+42, y, w-52, 48, 11, false, p.amber, "Windows OpenSSH Client (including ssh-keygen) is required to create the account-specific SSH key pair.")
		y += 58
	}
	if _, err := sshdiag.FindOpenSSH("ssh"); err != nil {
		a.roundBox(x, y, w, 42, 8, 0x3A2D1E, 0x76552C)
		a.glyphCentered(x+8, y, 28, 42, 17, 0xE756, p.amber)
		a.text(x+42, y, w-52, 42, 11, false, p.amber, "Windows OpenSSH Client not found. Install the optional OpenSSH Client Windows capability to run ssh myvps1.")
		y += 50
	}
	if len(s.Machines) == 0 {
		a.panel(x, y, w, 104)
		a.glyphCentered(x+10, y+10, 38, 28, 22, 0xE964, p.muted)
		a.text(x+58, y+10, w-72, 28, 16, true, p.fg, "No VPS machines to configure")
		a.text(x+58, y+42, w-72, 48, 12, false, p.muted, "Connect an InstaBox account and synchronize its real inventory. SSH aliases are created only for provider-returned machines.")
		return
	}
	// Keep selection stable while allowing a user to choose a machine from this page.
	ms := core.Filter(s, a.sshQuery, "ALL", true)
	if a.selected == "" && len(ms) > 0 {
		a.selected = ms[0].ID
		if ms[0].SSHAlias != "" {
			a.sshAlias = ms[0].SSHAlias
		} else {
			a.sshAlias = sshconfig.SuggestAlias(ms[0].Name)
		}
	}
	a.input(x, y, w/2-8, "SEARCH VPS", a.sshQuery, "sshSearch")
	a.text(x+w/2+8, y+27, w/2-8, 36, 11, false, p.muted, "Choose a VPS, set its local alias, then generate its OpenSSH host block.")
	y += 74
	listH := min(174, max(84, (a.h-y-330)))
	a.panel(x, y, w, listH)
	rowY := y + 7
	start := min(a.scroll/38, max(0, len(ms)-1))
	for _, m := range ms[start:] {
		if rowY+38 > y+listH-5 {
			break
		}
		m := m
		selected := m.ID == a.selected
		if selected {
			a.roundBox(x+7, rowY, w-14, 35, 6, p.selected, p.selected)
		}
		a.glyphCentered(x+8, rowY, 28, 35, 17, 0xE964, p.accent)
		a.text(x+43, rowY, w/3-40, 35, 12, true, p.fg, m.Name)
		aliasLabel := "No alias"
		if m.SSHAlias != "" {
			aliasLabel = "ssh " + m.SSHAlias
		}
		a.text(x+w/2, rowY, w/3-12, 35, 11, false, p.muted, aliasLabel)
		a.text(x+w-155, rowY, 140, 35, 10, false, a.color(m), displayMachineStatus(m))
		a.click(x+7, rowY, w-14, 35, func() {
			a.selected = m.ID
			a.selectedGroup = m.GroupID
			a.organizationTags = strings.Join(m.Tags, ", ")
			if m.SSHAlias != "" {
				a.sshAlias = m.SSHAlias
			} else {
				a.sshAlias = sshconfig.SuggestAlias(m.Name)
			}
			a.focus = ""
		})
		rowY += 38
	}
	y += listH + 12
	m, ok := core.Find(s, a.selected)
	if !ok || m.Demo {
		a.panel(x, y, w, 90)
		a.text(x+12, y+10, w-24, 70, 13, false, p.muted, "Select a real InstaBox VPS above to configure an SSH alias.")
		return
	}
	a.panel(x, y, w, 168)
	a.text(x+14, y+7, w-28, 25, 16, true, p.fg, "SSH alias · "+m.Name)
	a.input(x+14, y+35, min(340, w/2-25), "LOCAL HOST ALIAS", a.sshAlias, "sshAlias")
	a.text(x+w/2+8, y+61, w/2-22, 35, 12, false, p.muted, "After setup, connect from PowerShell with:")
	alias := strings.TrimSpace(a.sshAlias)
	if alias == "" {
		alias = sshconfig.SuggestAlias(m.Name)
	}
	a.roundBox(x+w/2+8, y+96, w/2-22, 36, 7, p.bg, p.edge)
	a.text(x+w/2+20, y+96, w/2-46, 36, 15, true, p.accent, "ssh "+alias)
	bx := x + 14
	if a.sshBusy {
		a.button(bx, y+116, 192, 36, "Working...", false, func() {})
	} else {
		a.button(bx, y+116, 192, 36, "Generate / update alias", true, func() {
			alias := strings.TrimSpace(a.sshAlias)
			if alias == "" {
				alias = sshconfig.SuggestAlias(m.Name)
				a.sshAlias = alias
			}
			if err := sshconfig.ValidateAlias(alias); err != nil {
				a.notice = err.Error()
				return
			}
			a.sshBusy = true
			mid := m.ID
			go func() {
				err := a.e.GenerateSSHConfig(mid, alias, a.sshConfigPath)
				msg := "SSH alias generated: ssh " + alias
				if err != nil {
					msg = "SSH setup failed: " + err.Error()
				}
				select {
				case a.uiMsg <- msg:
				default:
				}
			}()
		})
	}
	bx += 202
	a.button(bx, y+116, 155, 36, "Refresh certificate", false, func() {
		if a.sshBusy {
			return
		}
		a.sshBusy = true
		mid := m.ID
		go func() {
			err := a.e.RefreshSSHCertificate(mid)
			msg := "SSH certificate refreshed."
			if err != nil {
				msg = "Certificate refresh failed: " + err.Error()
			}
			select {
			case a.uiMsg <- msg:
			default:
			}
		}()
	})
	bx += 165
	a.button(bx, y+116, 102, 36, "Copy SSH", false, func() {
		if err := a.copyClipboard("ssh " + alias); err != nil {
			a.notice = err.Error()
		} else {
			a.notice = "Copied: ssh " + alias
		}
	})
	bx += 112
	a.button(bx, y+116, 118, 36, "Open terminal", false, func() {
		if err := sshconfig.ValidateAlias(m.SSHAlias); err != nil {
			a.notice = "Generate the SSH alias first."
			return
		}
		sshPath, err := sshdiag.FindOpenSSH("ssh")
		if err != nil {
			a.notice = "Windows OpenSSH Client is not installed. Enable the optional OpenSSH Client capability first."
			return
		}
		if err := exec.Command("cmd.exe", "/c", "start", "", sshPath, m.SSHAlias).Start(); err != nil {
			a.notice = "Could not open SSH terminal: " + err.Error()
		}
	})
	if m.SSHAlias != "" {
		a.button(x+w-144, y+7, 130, 29, "Remove alias", false, func() {
			a.ask("Remove the managed SSH Host block for "+m.SSHAlias+"? Other entries in your SSH config will be preserved.", func() {
				err := a.e.RemoveSSHConfig(m.ID, a.sshConfigPath)
				a.result(err, "Managed SSH alias removed")
				if err == nil {
					a.sshAlias = sshconfig.SuggestAlias(m.Name)
				}
			})
		})
	}
}

func (a *UI) copyClipboard(value string) error {
	text := syscall.StringToUTF16(value)
	if call(u, "OpenClipboard", a.hwnd) == 0 {
		return fmt.Errorf("could not open Windows clipboard")
	}
	defer call(u, "CloseClipboard")
	call(u, "EmptyClipboard")
	h := call(k, "GlobalAlloc", 0x0002, uintptr(len(text)*2))
	if h == 0 {
		return fmt.Errorf("could not allocate clipboard memory")
	}
	p := call(k, "GlobalLock", h)
	if p == 0 {
		call(k, "GlobalFree", h)
		return fmt.Errorf("could not lock clipboard memory")
	}
	copy(unsafe.Slice((*uint16)(unsafe.Pointer(p)), len(text)), text)
	call(k, "GlobalUnlock", h)
	if call(u, "SetClipboardData", 13, h) == 0 {
		call(k, "GlobalFree", h)
		return fmt.Errorf("could not copy command to clipboard")
	}
	runtime.KeepAlive(text)
	return nil
}

func (a *UI) paste(h uintptr) {
	if call(u, "OpenClipboard", h) == 0 {
		return
	}
	defer call(u, "CloseClipboard")
	handle := call(u, "GetClipboardData", 13)
	if handle == 0 {
		return
	}
	p := call(k, "GlobalLock", handle)
	if p == 0 {
		return
	}
	defer call(k, "GlobalUnlock", handle)
	n := call(k, "GlobalSize", handle) / 2
	if n > 4096 {
		n = 4096
	}
	for _, c := range unsafe.Slice((*uint16)(unsafe.Pointer(p)), int(n)) {
		if c == 0 {
			break
		}
		if c >= 32 {
			a.char(c)
		}
	}
}
