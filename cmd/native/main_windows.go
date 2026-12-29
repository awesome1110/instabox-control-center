package main

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"instabox.local/controlcenter/internal/appmanage"
	"instabox.local/controlcenter/internal/core"
	"instabox.local/controlcenter/internal/desktopviewer"
	"instabox.local/controlcenter/internal/opinsights"
	"instabox.local/controlcenter/internal/portable"
	"instabox.local/controlcenter/internal/preflight"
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
	"unicode/utf8"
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
	operationFilter, operationSearch                                                      string
	newGroupName, organizationTags, savedViewName                                         string
	selectedGroup, activeSavedView, updateManifestURL, updateStatus                       string
	updateDownloadStatus, updateStagedPath                                                string
	viewTag                                                                               string
	viewFavoritesOnly, viewCooldownOnly, viewStaleOnly, viewPendingOnly, viewSSHReadyOnly bool
	quietStart, quietEnd, quietZone, cooldownWarningMinutes                               string
	backupPassphrase, backupPassphraseConfirm                                             string
	backupStatus                                                                          string
	backupPolicy                                                                          appmanage.Policy
	backupPolicyLoaded, backupBusy                                                        bool
	backupCatalog                                                                         []appmanage.BackupItem
	backupCatalogLoadedAt                                                                 time.Time
	backupVerifiedPath                                                                    string
	backupVerifiedAt                                                                      time.Time
	aliasFor                                                                              string
	sshAlias, sshQuery, sshConfigPath                                                     string
	desktopMachine, desktopSearch, desktopWidth, desktopHeight, desktopStatus             string
	desktopBusy                                                                           bool
	desktopManager                                                                        *desktopviewer.Manager
	files                                                                                 fileState
	scheduleTime, scheduleZone, scheduleDays                                              string
	automationSearch                                                                      string
	metricsRaw, metricsError, metricsMachine                                              string
	usageRaw, usageError, usageAccount                                                    string
	usageBusy                                                                             bool
	usageLoadedAt                                                                         time.Time
	metricsBusy, metricsPollingActive                                                     bool
	metricsSince, metricsRequestSince, metricsLoadedSince                                 time.Duration
	metricsLastUpdated, metricsNextPoll                                                   time.Time
	metricsCancel                                                                         context.CancelFunc
	resourceAlertActive                                                                   map[string]bool
	selectedAccount                                                                       string
	replaceKey                                                                            bool
	live, connecting, liveActionsEnabled                                                  bool
	selectedIDs                                                                           map[string]bool
	machineQuickFilter                                                                    string
	sortByRuntime                                                                         bool
	trayAdded, exitRequested, startHidden, notificationsEnabled                           bool
	startAtLogin, startMinimizedAtLogin                                                   bool
	lastOpStates                                                                          map[string]string
	scroll                                                                                int
	hits                                                                                  []hit
	listRects                                                                             []listRect
	listPos                                                                               map[string]*int
	listPage                                                                              string
	contentTop                                                                            int
	palette                                                                               pal
	fonts                                                                                 map[string]uintptr
	uiMsg                                                                                 chan string
	sshDiagnosticReport                                                                   *sshdiag.Report
	sshDiagnosticBusy, updateBusy, updateDownloadBusy                                     bool
	updateDownloaded, updateDownloadTotal                                                 int64
	sshConnectionBusy                                                                     bool
	sshConnectionResult                                                                   *sshdiag.ConnectionResult
	sshConnectionMachine, sshCenterFilter                                                 string
	sshCenterOffset                                                                       int
	pageContentBottom                                                                     int
	updateResult                                                                          *update.Result
	preflightReport                                                                       *preflight.Report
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
	ui = &UI{e: e, dir: s.Dir, page: "Overview", filter: "ALL", fonts: map[string]uintptr{}, uiMsg: make(chan string, 32), live: true, liveActionsEnabled: true, selectedIDs: map[string]bool{}, startHidden: startHidden, notificationsEnabled: true, lastOpStates: map[string]string{}, cooldownSSHBusy: map[string]bool{}, lastAccountHealth: map[string]string{}, userScale: 1.0, dpi: 96, scale: 1.0, sshConfigPath: sshconfig.DefaultConfigPath(), desktopWidth: "1280", desktopHeight: "800", desktopManager: desktopviewer.NewManager(), scheduleTime: "09:00", scheduleZone: "Local", scheduleDays: "MON,WED,FRI", metricsSince: time.Hour, resourceAlertActive: map[string]bool{}, highContrast: readHighContrast(), keyboardFocus: -1}
	ui.loadUIScale()
	ui.loadNotificationSetting()
	ui.loadStartupSetting()
	if policy, policyErr := appmanage.LoadPolicy(ui.dir); policyErr != nil {
		ui.backupPolicy = appmanage.DefaultPolicy()
		ui.backupStatus = "Automatic backup policy could not be loaded: " + policyErr.Error()
	} else {
		ui.backupPolicy = policy
	}
	ui.backupPolicyLoaded = true
	if removed, cleanupErr := appmanage.CleanupTemporaryBackups(ui.dir); cleanupErr != nil {
		ui.backupStatus = "Could not clean interrupted temporary backup files: " + cleanupErr.Error()
	} else if len(removed) > 0 && ui.backupStatus == "" {
		ui.backupStatus = fmt.Sprintf("Cleaned %d incomplete temporary backup file(s) from a previous session.", len(removed))
	}
	if ui.backupStatus == "" {
		if ui.backupPolicy.Enabled {
			ui.backupStatus = "Automatic database snapshots are enabled. They run while Control Center is running, including minimized or in the tray."
		} else {
			ui.backupStatus = "Automatic backups are off. Enable them to schedule local database-only snapshots."
		}
	}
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
	call(syscall.NewLazyDLL("shell32.dll"), "DragAcceptFiles", h, 1)
	a.wireViewerFiles()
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
	case 0x0006: // WM_ACTIVATE
		if w&0xffff == 0 { // WA_INACTIVE
			a.metricsPollingActive = false
			a.metricsNextPoll = time.Time{}
			a.cancelMetricsRequest()
		}
		result := call(u, "DefWindowProcW", h, uintptr(m), w, l)
		invalidate(h)
		return result
	case 0x0005: // WM_SIZE
		if w == 1 { // SIZE_MINIMIZED
			a.metricsPollingActive = false
			a.metricsNextPoll = time.Time{}
			a.cancelMetricsRequest()
		}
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
		// Scroll only the part of the page under the pointer: a list when the
		// page has one, otherwise the page itself.
		if len(a.listRects) > 0 {
			pt := point{int32(int16(l)), int32(int16(l >> 16))}
			call(u, "ScreenToClient", h, P(unsafe.Pointer(&pt)))
			var target *int
			for _, lr := range a.listRects {
				r := lr.r
				if pt.X >= r.L && pt.X < r.R && pt.Y >= r.T && pt.Y < r.B {
					target = a.scrollRef(lr.key)
					break
				}
			}
			if target == nil {
				return 0
			}
			*target = max(0, *target-int(int16(w>>16))/120*84)
			invalidate(h)
			return 0
		}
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
		case 70: // Ctrl+F focuses the active page's search
			if call(u, "GetKeyState", 17)&0x8000 != 0 {
				switch a.page {
				case "VPS management", "Activity history":
					a.focus = "search"
				case "Operation queue":
					a.focus = "operationSearch"
				case "Automation history":
					a.focus = "automationSearch"
				case "Remote desktop":
					a.focus = "desktopSearch"
				default:
					a.page = "VPS management"
					a.scroll = 0
					a.focus = "search"
				}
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
			if strings.HasPrefix(msg, "FILES|") {
				a.applyFilesMsg(msg)
			} else if strings.HasPrefix(msg, "UPDATE_PROGRESS|") {
				parts := strings.SplitN(msg, "|", 3)
				if len(parts) == 3 {
					a.updateDownloaded, _ = strconv.ParseInt(parts[1], 10, 64)
					a.updateDownloadTotal, _ = strconv.ParseInt(parts[2], 10, 64)
					if a.updateDownloadTotal > 0 {
						a.updateDownloadStatus = fmt.Sprintf("Downloading signed release · %.1f / %.1f MiB", float64(a.updateDownloaded)/(1<<20), float64(a.updateDownloadTotal)/(1<<20))
					} else {
						a.updateDownloadStatus = fmt.Sprintf("Downloading signed release · %.1f MiB", float64(a.updateDownloaded)/(1<<20))
					}
				}
			} else if strings.HasPrefix(msg, "UPDATE_DOWNLOAD|") {
				a.updateDownloadBusy = false
				var payload struct {
					Path  string `json:"path"`
					Error string `json:"error"`
				}
				if err := json.Unmarshal([]byte(strings.TrimPrefix(msg, "UPDATE_DOWNLOAD|")), &payload); err != nil {
					a.updateDownloadStatus = "Could not read staged update result: " + err.Error()
				} else if payload.Error != "" {
					a.updateDownloadStatus = "Update download failed: " + payload.Error
					a.updateStagedPath = ""
				} else {
					a.updateStagedPath = payload.Path
					a.updateDownloadStatus = "Release downloaded, SHA-256 verified and Windows x64 executable validated. Close Control Center before running the installer."
					a.notice = "Verified update staged at " + payload.Path
				}
			} else if strings.HasPrefix(msg, "MIGRATION_SSH|") {
				parts := strings.SplitN(msg, "|", 4)
				if len(parts) == 4 {
					a.notice = fmt.Sprintf("Migration complete: %s SSH aliases refreshed, %s failed. %s", parts[1], parts[2], parts[3])
				}
			} else if strings.HasPrefix(msg, "SSH_CONNECT|") {
				parts := strings.SplitN(msg, "|", 3)
				a.sshConnectionBusy = false
				if len(parts) == 3 {
					a.sshConnectionMachine = parts[1]
					var result sshdiag.ConnectionResult
					if err := json.Unmarshal([]byte(parts[2]), &result); err != nil {
						a.notice = "Could not read SSH connection test result: " + err.Error()
					} else {
						a.sshConnectionResult = &result
						if result.Success {
							a.notice = "SSH handshake succeeded for " + result.Alias + "."
						} else {
							a.notice = "SSH handshake failed for " + result.Alias + "."
						}
					}
				}
			} else if strings.HasPrefix(msg, "DESKTOP|") {
				a.desktopBusy = false
				var payload struct {
					Status string `json:"status"`
					Error  string `json:"error"`
				}
				if err := json.Unmarshal([]byte(strings.TrimPrefix(msg, "DESKTOP|")), &payload); err != nil {
					a.desktopStatus = "Could not read remote desktop result: " + err.Error()
				} else if payload.Error != "" {
					a.desktopStatus = "Remote desktop failed: " + payload.Error
					a.notice = a.desktopStatus
				} else {
					a.desktopStatus = payload.Status
					a.notice = payload.Status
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
			} else if strings.HasPrefix(msg, "AUTO_BACKUP|") {
				var payload struct {
					Policy  appmanage.Policy     `json:"policy"`
					Item    appmanage.BackupItem `json:"item"`
					Deleted int                  `json:"deleted"`
					Error   string               `json:"error"`
				}
				a.backupBusy = false
				if err := json.Unmarshal([]byte(strings.TrimPrefix(msg, "AUTO_BACKUP|")), &payload); err != nil {
					a.backupStatus = "Could not read backup result: " + err.Error()
				} else {
					a.backupPolicy = payload.Policy
					a.backupCatalogLoadedAt = time.Time{}
					if payload.Error != "" {
						a.backupStatus = "Database snapshot needs attention: " + payload.Error
					} else {
						a.backupStatus = fmt.Sprintf("Database snapshot verified: %s · %d old automatic snapshot(s) removed", payload.Item.Name, payload.Deleted)
						a.backupVerifiedPath = payload.Item.Path
						a.backupVerifiedAt = time.Now()
					}
				}
			} else if strings.HasPrefix(msg, "BACKUP_VERIFY|") {
				var payload struct {
					Path  string `json:"path"`
					Error string `json:"error"`
				}
				a.backupBusy = false
				if err := json.Unmarshal([]byte(strings.TrimPrefix(msg, "BACKUP_VERIFY|")), &payload); err != nil {
					a.backupStatus = "Could not read verification result: " + err.Error()
				} else if payload.Error != "" {
					a.backupStatus = "Backup verification failed: " + payload.Error
					a.backupVerifiedPath = ""
				} else {
					a.backupStatus = "SQLite quick_check and application-state validation passed for " + filepath.Base(payload.Path)
					a.backupVerifiedPath = payload.Path
					a.backupVerifiedAt = time.Now()
				}
			} else if strings.HasPrefix(msg, "BACKUP_RESTORE|") {
				var payload struct {
					Path   string `json:"path"`
					Safety string `json:"safety"`
					Error  string `json:"error"`
				}
				a.backupBusy = false
				if err := json.Unmarshal([]byte(strings.TrimPrefix(msg, "BACKUP_RESTORE|")), &payload); err != nil {
					a.backupStatus = "Could not read restore result: " + err.Error()
				} else if payload.Error != "" {
					a.backupStatus = "Restore failed: " + payload.Error
					if payload.Safety != "" {
						a.backupStatus += " · Verified safety snapshot: " + filepath.Base(payload.Safety)
					}
				} else {
					a.backupStatus = "Database restored from " + filepath.Base(payload.Path) + " · Safety snapshot: " + filepath.Base(payload.Safety)
					a.selected, a.query, a.selectedAccount = "", "", ""
					a.selectedIDs = map[string]bool{}
					a.liveActionsEnabled = true
					a.e.SetLiveWritesEnabled(true)
					a.backupCatalogLoadedAt = time.Time{}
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
					if a.updateResult == nil || a.updateResult.Manifest.SHA256 != payload.Result.Manifest.SHA256 {
						a.updateStagedPath = ""
						a.updateDownloadStatus = ""
					}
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
				a.cancelMetricsRequest()
				if len(parts) == 4 {
					if parts[2] == "OK" {
						a.metricsMachine = parts[1]
						a.metricsLoadedSince = a.metricsRequestSince
						a.metricsRaw = parts[3]
						a.metricsError = ""
						a.metricsLastUpdated = time.Now()
						a.metricsNextPoll = time.Now().Add(metricsPollInterval)
					} else if strings.Contains(strings.ToLower(parts[3]), "context canceled") {
						a.metricsError = ""
						a.metricsNextPoll = time.Time{}
					} else {
						a.metricsError = parts[3]
						a.metricsNextPoll = time.Now().Add(metricsPollInterval)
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
		a.maybeRunScheduledDatabaseBackup()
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
			if machine.Demo || machine.SSHCertificateExpiresAt.IsZero() || machine.SSHCertificateExpiresAt.Before(time.Now()) || machine.SSHCertificateExpiresAt.After(time.Now().Add(core.SSHCertificateWarningWindow)) {
				continue
			}
			if !machine.SSHCertificateExpiryNotifiedAt.IsZero() && time.Since(machine.SSHCertificateExpiryNotifiedAt) < 24*time.Hour {
				continue
			}
			if a.notifyEvent("certificate_expiry", "SSH certificate expiring", machine.Name+" · expires "+machine.SSHCertificateExpiresAt.Local().Format("2006-01-02 15:04 MST")) {
				_ = a.e.MarkCertificateExpiryNotified(machine.ID, time.Now().UTC())
			}
		}
		a.metricsMonitorTick(h)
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
	case 0x0233: // WM_DROPFILES
		a.handleDrop(w)
		invalidate(h)
		return 0
	case 0x0010:
		a.metricsPollingActive = false
		a.metricsNextPoll = time.Time{}
		a.cancelMetricsRequest()
		if a.trayAdded && !a.exitRequested {
			call(u, "ShowWindow", h, 0)
			a.notify("Monitoring continues", "InstaBox Control Center is still monitoring in the system tray.")
			return 0
		}
		call(u, "DestroyWindow", h)
		return 0
	case 0x0002:
		a.cancelMetricsRequest()
		if a.desktopManager != nil {
			_ = a.desktopManager.CloseAll()
		}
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
	case "operationSearch":
		p = &a.operationSearch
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
	case "desktopSearch":
		p = &a.desktopSearch
	case "filesRemoteDir":
		p = &a.files.remoteDir
	case "filesRemotePath":
		p = &a.files.remotePath
	case "desktopWidth":
		p = &a.desktopWidth
	case "desktopHeight":
		p = &a.desktopHeight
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
	case "automationSearch":
		p = &a.automationSearch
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
	if y < a.contentTop || y+h > a.h {
		return
	}
	x0, y0, x1, y1 := a.px(x), a.px(y), a.px(x+w), a.px(y+h)
	a.hits = append(a.hits, hit{rect{int32(x0), int32(y0), int32(x1), int32(y1)}, f})
}
func (a *UI) button(x, y, w, h int, s string, primary bool, f func()) {
	if y < a.contentTop || y+h > a.h {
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
	a.text(x, y, w, 24, 12, false, a.palette.muted, sentence(label))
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
	if call(u, "MessageBoxW", a.hwnd, W(s), W("Confirm action"), 0x24) == 6 {
		f()
	}
}
func (a *UI) render() {
	s, err := a.e.Snapshot()
	a.palette = palette(s.Light, a.highContrast)
	p := a.palette
	a.hits = nil
	a.listRects = nil
	if a.page != a.listPage {
		a.listPage, a.listPos = a.page, nil
	}
	a.contentTop = 0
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
	current, _ := sectionFor(a.page)
	rowH, navGap, navStart := 40, 48, 100
	if a.h < 700 {
		rowH, navGap, navStart = 25, 27, 70
	}
	if a.h < 560 {
		navStart = 60
	}
	fitGap := (a.h - navStart - 76) / len(navSections)
	if fitGap < navGap {
		navGap = max(16, fitGap)
		rowH = max(14, navGap-2)
	}
	for i := range navSections {
		sec := &navSections[i]
		v := sec.tabs[0].page
		isCur := sec == current
		y := navStart + i*navGap
		if y+rowH > a.h-56 {
			continue
		}
		if isCur {
			a.roundBox(8, y, sidebarW-16, rowH-2, 8, p.selected, p.selected)
			a.box(8, y+5, 3, rowH-12, p.accent)
		}
		idx := len(a.focusables)
		if idx == a.keyboardFocus {
			focusFill := p.side
			if isCur {
				focusFill = p.selected
			}
			// Draw focus decoration before text and glyphs so it never obscures labels.
			a.roundBox(8, y, sidebarW-16, rowH-2, 8, focusFill, p.accent)
		}
		iconColor := p.muted
		if isCur {
			iconColor = p.accent
		}
		a.glyphCentered(12, y, 32, rowH-2, 17, sec.glyph, iconColor)
		if sidebarW > 100 {
			a.text(49, y, sidebarW-61, rowH-2, 13, isCur, p.fg, sec.name)
		}
		a.focusables = append(a.focusables, focusTarget{label: sec.name, action: func() {
			if !isCur {
				a.page = v
				a.scroll = 0
				a.focus = ""
			}
		}})
		a.click(8, y, sidebarW-16, rowH-2, func() {
			if !isCur {
				a.page = v
				a.scroll = 0
				a.focus = ""
			}
		})
	}
	if sidebarW > 100 {
		a.text(22, a.h-67, 170, 24, 12, true, p.green, "● Native Windows UI")
		a.text(22, a.h-40, 170, 20, 11, false, p.muted, core.Version)
	} else {
		a.text(12, a.h-38, 52, 22, 9, true, p.muted, core.Version)
	}
	x := sidebarW + 24
	ww := a.w - x - 24
	a.box(sidebarW, 0, a.w-sidebarW, 55, p.side)
	a.pageContentBottom = 0
	crumbSec, crumbTab := sectionFor(a.page)
	crumb := crumbSec.name
	if len(crumbSec.tabs) < 2 {
		crumb = "InstaBox Control Center"
	}
	a.text(x, 0, max(120, ww-270), 55, 13, true, p.muted, crumb)
	a.statusPill(a.w-238, 11, 214, 33, "LIVE WRITES ENABLED", p.green)
	a.glyphCentered(x, 70, 28, 40, 20, pageGlyph(a.page), p.accent)
	a.text(x+36, 70, ww-36, 40, 22, true, p.fg, crumbTab)
	if d := pageDescription[a.page]; d != "" {
		descX := x + 36 + utf8.RuneCountInString(crumbTab)*12 + 24
		a.text(descX, 74, max(0, x+ww-descX), 36, 13, false, p.muted, d)
	}
	if len(crumbSec.tabs) > 1 {
		a.navTabs(x, 117, ww)
	}
	if ww < 430 {
		a.text(x, 150, ww, 60, 15, false, p.amber, "Enlarge the window or reduce application scaling to use this page.")
		return
	}
	// Page content scrolls underneath the fixed header: clip it, and ignore
	// clicks on anything that has scrolled out of view.
	a.contentTop = 150
	savedDC := call(g, "SaveDC", a.dc)
	call(g, "IntersectClipRect", a.dc, 0, uintptr(a.px(150)), uintptr(a.px(a.w)), uintptr(a.px(a.h-34)))
	switch a.page {
	case "Overview":
		a.overview(s, x, 155, ww)
	case "Fleet health":
		a.fleetHealth(s, x, 155, ww)
	case "Fleet intelligence":
		a.fleetIntelligence(s, x, 155, ww)
	case "VPS organization":
		a.organization(s, x, 155, ww)
	case "SSH diagnostics":
		a.sshDiagnostics(s, x, 155, ww)
	case "SSH connection center":
		a.sshConnectionCenter(s, x, 155, ww)
	case "Remote desktop":
		a.remoteDesktop(s, x, 155, ww)
	case "File transfer":
		a.filesPage(s, x, 155, ww)
	case "Diagnostics & updates":
		a.diagnosticsAndUpdates(s, x, 155, ww)
	case "Backup manager":
		a.backupManager(s, x, 155, ww)
	case "VPS management":
		a.machines(s, x, 155, ww)
	case "SSH aliases":
		a.sshAliases(s, x, 155, ww)
	case "VPS details":
		a.machineDetails(s, x, 155, ww)
	case "Accounts":
		a.accounts(s, x, 155, ww)
	case "Automation center":
		a.tasks(s, x, 155, ww)
	case "Automation history":
		a.automationHistory(s, x, 155, ww)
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
	call(g, "RestoreDC", a.dc, savedDC)
	a.contentTop = 0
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
	if a.page == "Overview" && a.pageContentBottom > a.h-34 {
		status += " · Scroll to see more"
	}
	a.text(x, a.h-34, ww, 34, 12, false, p.muted, status)
}
func pageGlyph(page string) rune {
	switch page {
	case "Overview":
		return 0xE80F
	case "Fleet health":
		return 0xE9D9
	case "Fleet intelligence":
		return 0xE9D2
	case "VPS organization":
		return 0xE8D2
	case "SSH diagnostics":
		return 0xE8A5
	case "SSH connection center":
		return 0xE756
	case "Remote desktop":
		return 0xE8B9
	case "File transfer":
		return 0xE8B7
	case "Diagnostics & updates":
		return 0xE946
	case "Backup manager":
		return 0xE74E
	case "VPS management":
		return 0xE964
	case "SSH aliases":
		return 0xE756
	case "VPS details":
		return 0xE8A5
	case "Accounts":
		return 0xE77B
	case "Automation center":
		return 0xE787
	case "Automation history":
		return 0xE81C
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

func (a *UI) dashboardMetricCard(x, y, w, h int, label, value string, glyph rune, valueColor uint32, action func()) {
	if y < 0 || y+h > a.h {
		return
	}
	p := a.palette
	a.panel(x, y, w, h)
	idx := len(a.focusables)
	if idx == a.keyboardFocus {
		a.roundBox(x+1, y+1, w-2, h-2, 10, p.panel, p.accent)
	}
	a.glyphCentered(x+12, y+10, 28, h-20, 18, glyph, p.muted)
	a.text(x+50, y+9, w-60, 19, 12, false, p.muted, sentence(label))
	a.text(x+50, y+28, w-60, h-33, 22, true, valueColor, value)
	a.focusables = append(a.focusables, focusTarget{label: "Open " + sentence(label), action: action})
	a.click(x, y, w, h, func() {
		a.focus = ""
		if action != nil {
			action()
		}
	})
}

func (a *UI) showVPS(filter, quickFilter string) {
	a.page = "VPS management"
	a.filter = filter
	a.machineQuickFilter = quickFilter
	a.activeSavedView = ""
	a.query = ""
	a.scroll = 0
	a.focus = ""
}

func (a *UI) overview(s core.State, x, y, w int) {
	p := a.palette
	now := time.Now()
	ms := core.Filter(s, "", "ALL", a.live)
	running, paused := 0, 0
	var total time.Duration
	for _, m := range ms {
		if m.State == "RUNNING" && !m.Uncertain {
			running++
		}
		if m.State == "PAUSED" && !m.Uncertain {
			paused++
		}
		total += a.e.RuntimeTotal(m.ID, core.Today(now), now)
	}
	health := core.SummarizeFleet(s, now.UTC())

	a.text(x, y, w, 24, 15, true, p.fg, "Fleet")
	y += 30
	cols := 4
	if w < 760 {
		cols = 2
	}
	gap := 10
	cw := (w - gap*(cols-1)) / cols
	primary := []struct {
		label  string
		value  string
		glyph  rune
		color  uint32
		action func()
	}{
		{"MACHINES", fmt.Sprint(len(ms)), 0xE964, p.fg, func() { a.showVPS("ALL", "") }},
		{"RUNNING", fmt.Sprint(running), 0xE768, p.green, func() { a.showVPS("RUNNING", "") }},
		{"PAUSED", fmt.Sprint(paused), 0xE769, p.amber, func() { a.showVPS("PAUSED", "") }},
		{"RUNTIME TODAY", core.Duration(total), 0xE823, p.accent, func() { a.page = "Runtime reports"; a.scroll = 0 }},
	}
	rows := (len(primary) + cols - 1) / cols
	for i, m := range primary {
		a.dashboardMetricCard(x+(i%cols)*(cw+gap), y+(i/cols)*82, cw, 72, m.label, m.value, m.glyph, m.color, m.action)
	}
	y += rows*82 + 10

	// Issues: show only what needs a look, as compact chips. All-clear shows nothing.
	secondary := []struct {
		label  string
		value  string
		glyph  rune
		color  uint32
		action func()
	}{
		{"STALE INVENTORY", fmt.Sprint(health.Stale), 0xE7BA, p.amber, func() { a.page = "Fleet health"; a.scroll = 0 }},
		{"COOLDOWNS", fmt.Sprint(health.Cooldown), 0xE787, p.amber, func() { a.page = "Runtime & cooldown"; a.scroll = 0 }},
		{"MACHINES WITH OPS", fmt.Sprint(health.PendingOperations), 0xE823, p.accent, func() { a.page = "Operation queue"; a.scroll = 0 }},
		{"SSH SETUP NEEDED", fmt.Sprint(health.SSHNeedsSetup), 0xE756, p.red, func() { a.page = "SSH connection center"; a.sshCenterFilter = "NEEDS SETUP"; a.scroll = 0 }},
	}
	chipX := x
	for _, m := range secondary {
		if m.value == "0" {
			continue
		}
		m := m
		label := m.value + " " + chipNoun(m.label)
		cwid := 40 + 8*utf8.RuneCountInString(label)
		if chipX+cwid > x+w {
			break
		}
		a.statusChip(chipX, y, cwid, 30, label, m.color, m.action)
		chipX += cwid + 8
	}
	if chipX > x {
		y += 44
	}

	a.text(x, y, w, 24, 15, true, p.fg, "Quick actions")
	y += 29
	type quickAction struct {
		label   string
		primary bool
		run     func()
	}
	actions := []quickAction{
		{"Open machines", false, func() { a.showVPS("ALL", "") }},
		{"Connect with SSH", false, func() { a.page = "SSH connection center"; a.sshCenterFilter = "ALL"; a.scroll = 0 }},
		{"Sync all workspaces", false, func() {
			started, failed := 0, 0
			for _, account := range s.Accounts {
				if !account.Enabled || account.Demo {
					continue
				}
				if err := a.e.RefreshAccount(account.ID); err != nil {
					failed++
				} else {
					started++
				}
			}
			a.notice = fmt.Sprintf("Sync requested for %d enabled workspace(s); %d could not be queued.", started, failed)
		}},
	}
	quickCols := 3
	if w < 700 {
		quickCols = 1
	}
	quickGap := 8
	quickW := (w - quickGap*(quickCols-1)) / quickCols
	for i, item := range actions {
		item := item
		a.button(x+(i%quickCols)*(quickW+quickGap), y+(i/quickCols)*39, quickW, 32, item.label, item.primary, item.run)
	}
	y += ((len(actions)+quickCols-1)/quickCols)*39 + 8

	// Distribution remains a trustworthy snapshot of provider-backed inventory.
	a.panel(x, y, w, 100)
	a.text(x+14, y+7, w-28, 25, 16, true, p.fg, "Fleet distribution")
	barX, barW := x+14, w-28
	a.box(barX, y+42, barW, 12, p.edge)
	if len(ms) > 0 {
		rw := barW * running / len(ms)
		pw := barW * paused / len(ms)
		a.box(barX, y+42, rw, 12, p.green)
		a.box(barX+rw, y+42, pw, 12, p.amber)
	}
	a.text(x+14, y+64, w-28, 25, 11, false, p.muted, fmt.Sprintf("%d running  ·  %d paused  ·  %d other / uncertain  ·  %d connected workspaces  ·  %d degraded", running, paused, len(ms)-running-paused, health.ConnectedAccounts, health.DegradedAccounts))
	y += 112

	// Fixed summary above; the two lists below fill the rest of the page and
	// scroll on their own.
	two := w >= 900
	type attentionItem struct {
		machine core.Machine
		issues  []string
		score   int
	}
	attention := make([]attentionItem, 0)
	for _, m := range ms {
		issues := make([]string, 0, 4)
		score := 0
		if core.IsMachineStale(m, now.UTC()) {
			issues = append(issues, "STALE DATA")
			score += 4
		}
		if m.CooldownUntil.After(now) {
			issues = append(issues, "COOLDOWN · "+core.CooldownRemaining(time.Until(m.CooldownUntil)))
			score += 2
		}
		if m.SSHAlias == "" {
			issues = append(issues, "SSH NOT CONFIGURED")
			score++
		} else if !m.SSHCertificateExpiresAt.IsZero() {
			if !m.SSHCertificateExpiresAt.After(now) {
				issues = append(issues, "SSH CERT EXPIRED")
				score += 4
			} else if m.SSHCertificateExpiresAt.Sub(now) <= core.SSHCertificateWarningWindow {
				issues = append(issues, "SSH CERT EXPIRING")
				score += 3
			}
		}
		for _, op := range s.Operations {
			if op.MachineID == m.ID && (op.State == "INTERRUPTED" || op.State == "RECONCILIATION_REQUIRED" || op.State == "UNCERTAIN" || op.State == "TIMED_OUT") {
				issues = append(issues, "OPERATION REVIEW")
				score += 5
				break
			}
		}
		if len(issues) > 0 {
			attention = append(attention, attentionItem{machine: m, issues: issues, score: score})
		}
	}
	sort.SliceStable(attention, func(i, j int) bool {
		if attention[i].score != attention[j].score {
			return attention[i].score > attention[j].score
		}
		return strings.ToLower(attention[i].machine.Name) < strings.ToLower(attention[j].machine.Name)
	})
	accounts := append([]core.Account(nil), s.Accounts...)
	sort.Slice(accounts, func(i, j int) bool { return strings.ToLower(accounts[i].Name) < strings.ToLower(accounts[j].Name) })

	drawAttention := func(lx, lw, ly, lh int) {
		a.text(lx, ly, lw, 26, 17, true, p.fg, fmt.Sprintf("Needs attention · %d", len(attention)))
		ly += 31
		lh -= 31
		if len(attention) == 0 {
			a.panel(lx, ly, lw, 50)
			a.glyphCentered(lx+10, ly+8, 28, 32, 18, 0xE73E, p.green)
			a.text(lx+48, ly, lw-60, 50, 12, false, p.green, "No immediate fleet issues detected in the latest locally available state.")
			return
		}
		start := a.listScrollKeyed("attention", lx, lw, ly, lh, len(attention), 47)
		for _, item := range attention[start:] {
			if ly+43 > a.h-34-8 {
				break
			}
			m := item.machine
			a.panel(lx, ly, lw, 43)
			a.text(lx+10, ly+2, lw/3-16, 19, 12, true, p.fg, m.Name)
			a.text(lx+10, ly+21, lw/3-16, 18, 9, false, p.muted, core.AccountName(s, m.Account))
			a.text(lx+lw/3, ly, lw*2/3-112, 43, 10, false, p.amber, strings.Join(item.issues, " · "))
			a.button(lx+lw-88, ly+7, 78, 29, "Details", false, func() {
				a.selected = m.ID
				a.selectedGroup = m.GroupID
				a.organizationTags = strings.Join(m.Tags, ", ")
				a.page = "VPS details"
				a.scroll = 0
			})
			ly += 47
		}
	}
	drawSync := func(lx, lw, ly, lh int) {
		a.text(lx, ly, lw, 26, 17, true, p.fg, "Workspace sync")
		ly += 31
		lh -= 31
		if len(accounts) == 0 {
			a.panel(lx, ly, lw, 70)
			a.text(lx+12, ly+6, lw-24, 23, 15, true, p.fg, "Connect your first InstaBox workspace")
			a.text(lx+12, ly+31, lw-24, 31, 11, false, p.muted, "Add an account-specific API key to load provider-backed VPS inventory.")
			a.button(lx+lw-160, ly+17, 146, 34, "Connect account", true, func() { a.page = "Accounts"; a.scroll = 0 })
			return
		}
		start := a.listScrollKeyed("sync", lx, lw, ly, lh, len(accounts), 43)
		for _, ac := range accounts[start:] {
			if ly+39 > a.h-34-8 {
				break
			}
			ac := ac
			status, color := "CONNECTED", p.green
			if !ac.Enabled {
				status, color = "DISABLED", p.muted
			} else if ac.RateLimitedUntil.After(now) {
				status, color = "RATE LIMITED", p.amber
			} else if ac.LastSync.IsZero() || strings.Contains(strings.ToLower(ac.Health), "failed") || strings.Contains(strings.ToLower(ac.Health), "unavailable") || strings.Contains(strings.ToLower(ac.Health), "reconnect") {
				status, color = "NEEDS ATTENTION", p.red
			} else if now.Sub(ac.LastSync) > 2*time.Minute {
				status, color = "SYNC AGING", p.amber
			}
			last := "Never synced"
			if !ac.LastSync.IsZero() {
				age := now.Sub(ac.LastSync)
				if age < 0 {
					age = 0
				}
				last = "Last sync " + core.Duration(age) + " ago"
			}
			a.panel(lx, ly, lw, 39)
			a.text(lx+10, ly, lw/3-15, 39, 11, true, p.fg, ac.Name)
			a.text(lx+lw/3, ly, lw/3, 39, 10, false, p.muted, last)
			a.text(lx+lw*2/3, ly, lw/4-70, 39, 10, true, color, status)
			a.button(lx+lw-72, ly+5, 62, 29, "Sync", false, func() { a.result(a.e.RefreshAccount(ac.ID), "Workspace sync requested") })
			ly += 43
		}
	}
	avail := a.h - 34 - 8 - y
	if two {
		colW := (w - 16) / 2
		drawAttention(x, colW, y, avail)
		drawSync(x+colW+16, w-colW-16, y, avail)
	} else {
		half := avail / 2
		drawAttention(x, w, y, half-6)
		drawSync(x, w, y+half+6, half-6)
	}
	a.pageContentBottom = y
}

func (a *UI) machines(s core.State, x, y, w int) {
	p := a.palette
	// One filter bar: search, then status filters, then quick filters. The quick
	// filters toggle (click an active one again to clear it) and combine with the
	// status filter. On narrow windows the buttons wrap onto a second row.
	type filterBtn struct {
		label  string
		active bool
		run    func()
	}
	var buttons []filterBtn
	for _, v := range []string{"ALL", "RUNNING", "PAUSED", "STOPPED"} {
		v := v
		buttons = append(buttons, filterBtn{sentence(v), a.filter == v, func() { a.filter = v; a.activeSavedView = ""; a.scroll = 0 }})
	}
	statusCount := len(buttons)
	for _, item := range []struct{ label, key string }{
		{"Favorites", "favorites"}, {"Cooldown", "cooldown"}, {"Stale", "stale"}, {"Pending", "pending"}, {"SSH ready", "ssh-ready"},
	} {
		item := item
		buttons = append(buttons, filterBtn{item.label, a.activeSavedView == "" && a.machineQuickFilter == item.key, func() {
			if a.machineQuickFilter == item.key {
				a.machineQuickFilter = ""
			} else {
				a.machineQuickFilter = item.key
			}
			a.activeSavedView = ""
			a.scroll = 0
		}})
	}
	const fgap, groupGap = 6, 14
	drawButtons := func(bx, by, bw int, list []filterBtn, first int) {
		n := len(list)
		extra := 0
		if first == 0 && n > statusCount {
			extra = groupGap
		}
		cw := (bw - fgap*(n-1) - extra) / n
		cx := bx
		for k, b := range list {
			if k == statusCount && extra > 0 {
				cx += groupGap
			}
			b := b
			a.button(cx, by, cw, 36, b.label, b.active, b.run)
			cx += cw + fgap
		}
	}
	// Natural width per button from its label, so no label is ever truncated.
	natural := make([]int, len(buttons))
	naturalTotal := groupGap + fgap*(len(buttons)-1)
	for k, b := range buttons {
		natural[k] = max(64, 9*utf8.RuneCountInString(b.label)+36)
		naturalTotal += natural[k]
	}
	const searchW = 230
	if avail := w - searchW - 16; avail >= naturalTotal {
		a.input(x, y, searchW, "Search machines", a.query, "search")
		share := (avail - naturalTotal) / len(buttons) // spread leftover space evenly
		cx := x + searchW + 16
		for k, b := range buttons {
			if k == statusCount {
				cx += groupGap
			}
			b := b
			a.button(cx, y+26, natural[k]+share, 36, b.label, b.active, b.run)
			cx += natural[k] + share + fgap
		}
		y += 77
	} else {
		a.input(x, y, w, "Search machines", a.query, "search")
		y += 70
		drawButtons(x, y, w, buttons[:statusCount], statusCount)
		y += 42
		drawButtons(x, y, w, buttons[statusCount:], statusCount)
		y += 46
	}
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
			a.button(x+w-132, y-36, 132, 28, "Clear saved view", false, func() { a.activeSavedView = ""; a.machineQuickFilter = ""; a.query = ""; a.filter = "ALL" })
		}
	} else if a.machineQuickFilter != "" {
		view := core.SavedView{Query: a.query, StateFilter: a.filter}
		switch a.machineQuickFilter {
		case "favorites":
			view.FavoritesOnly = true
		case "cooldown":
			view.CooldownOnly = true
		case "stale":
			view.StaleOnly = true
		case "pending":
			view.PendingOnly = true
		case "ssh-ready":
			view.SSHReadyOnly = true
		}
		ms = core.FilterSavedView(s, view, time.Now().UTC())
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
		a.text(x, y, w-160, 34, 12, false, p.muted, "Tick machines to pause or resume several at once.")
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
		a.text(x+12, y+56, w-24, 19, 11, false, p.muted, "Template: "+m.Template+regionSuffix(m.Region)+"  ·  "+m.Health+"  ·  "+friendlyConfidence(core.Confidence(m)))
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
	a.text(x+32, y, w/3-30, 27, 12, false, p.muted, "Machine")
	// Location comes from the machine's own public IP, looked up over SSH while
	// it is running.
	statusW, sessionX, totalX := w/5-8, w*2/3, w*5/6
	a.text(x+w*17/30, y, w/8, 27, 12, false, p.muted, "Location")
	a.text(x+w/3, y, statusW, 27, 12, false, p.muted, "Status")
	a.text(x+sessionX, y, w/6, 27, 12, false, p.muted, "This session")
	a.text(x+totalX, y, w/5, 27, 12, false, p.muted, "Total runtime")
	y += 29
	start := a.listScroll(x, w, y, len(ms), 46)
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
		status := friendlyStatus(m)
		a.text(x+w/3, y, statusW, 24, 12, true, a.color(m), status)
		a.text(x+w/3, y+22, statusW, 20, 10, false, p.muted, friendlyConfidence(core.Confidence(m)))
		// Only running machines are looked up, so only they show a location.
		location := "—"
		if m.State == "RUNNING" && !m.Uncertain && strings.TrimSpace(m.Location) != "" {
			location = m.Location
		}
		a.text(x+w*17/30, y, w/8-6, 44, 12, false, p.fg, location)
		a.text(x+sessionX, y, w/6, 44, 12, false, p.fg, runtimeOrDash(a.e.CurrentDuration(m.ID)))
		a.text(x+totalX, y, w/5-8, 44, 12, false, p.fg, runtimeOrDash(a.e.RuntimeTotal(m.ID, time.Time{}, time.Now())))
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
		a.text(x+16, y+12, w-32, 62, 15, false, p.muted, "Select a machine in All machines to inspect its runtime sessions, provider metadata and operation history.")
		return
	}
	now := time.Now()
	a.panel(x, y, w, 78)
	a.text(x+14, y+5, w-28, 28, 20, true, p.fg, m.Name+" · "+m.State)
	a.text(x+14, y+36, w-28, 26, 12, false, p.muted, "Account: "+core.AccountName(s, m.Account)+" · Provider ID: "+m.ProviderID+" · "+friendlyConfidence(core.Confidence(m)))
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
	a.text(x+12, y+29, w-24, 18, 10, false, p.muted, fmt.Sprintf("Provider state: %s · Template: %s%s · vCPU: %d · RAM: %d MiB · Disk: %d GiB", m.ProviderState, m.Template, strings.ReplaceAll(regionSuffix(m.Region), "  ·  ", " · "), m.VCPUs, m.MemoryMiB, m.DiskGiB))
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
	a.note(x+330, y+117, w-345, 34, 11, false, p.muted, "Key is never stored in the SQLite database. Use machines:read for monitoring. Use machines:write for pause/resume and SSH certificate/config generation (write includes read); delete scope is unnecessary.")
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
		a.button(x+w-436, y+9, 64, 32, "Sync", false, func() { a.result(a.e.RefreshAccount(ac.ID), "Account synchronization requested") })
		toggleLabel := "Disable"
		if !ac.Enabled {
			toggleLabel = "Enable"
		}
		a.button(x+w-364, y+9, 72, 32, toggleLabel, false, func() { a.result(a.e.Toggle(ac.ID), "Account enabled state updated") })
		a.button(x+w-284, y+9, 72, 32, "Rename", false, func() { a.selectedAccount = ac.ID; a.replaceKey = false; a.name = ac.Name; a.focus = "name" })
		if !ac.Demo {
			a.button(x+w-204, y+9, 104, 32, "Replace key", false, func() { a.selectedAccount = ac.ID; a.replaceKey = true; a.name = ac.Name; a.key = ""; a.focus = "key" })
		}
		a.button(x+w-92, y+9, 80, 32, "Remove", false, func() {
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
			if _, ok := v[len(v)-1].(map[string]any); ok {
				flattenMetricValue(v[len(v)-1], prefix+" (latest sample)", lines, depth+1)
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
		if n, err := v.Float64(); err == nil {
			flattenMetricValue(n, prefix, lines, depth+1)
		}
	case string:
		if strings.Contains(strings.ToLower(prefix), "time") || strings.Contains(strings.ToLower(prefix), "at") || strings.Contains(strings.ToLower(prefix), "timestamp") {
			*lines = append(*lines, metricLine{Label: prefix, Value: v})
		}
	}
}

func formatMetricNumber(v float64, label string) string {
	if strings.Contains(label, "bytes") || strings.Contains(label, "memory") || strings.Contains(label, "disk") || strings.Contains(label, "network") {
		units := []string{"B", "KiB", "MiB", "GiB", "TiB"}
		n, i := v, 0
		for n >= 1024 && i < len(units)-1 {
			n /= 1024
			i++
		}
		return strconv.FormatFloat(n, 'f', 2, 64) + " " + units[i]
	}
	return strconv.FormatFloat(v, 'f', 2, 64)
}

func (a *UI) loadMetrics(mid string, since time.Duration) {
	a.metricsSince = since
	if a.metricsBusy {
		if a.metricsRequestSince != since && a.metricsCancel != nil {
			a.metricsCancel()
		}
		return
	}
	a.metricsBusy = true
	a.metricsError = ""
	a.metricsRequestSince = since
	a.metricsNextPoll = time.Time{}
	ctx, cancel := context.WithCancel(context.Background())
	a.metricsCancel = cancel
	go func() {
		raw, err := a.e.FetchMetricsContext(ctx, mid, time.Now().Add(-since))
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
	a.note(x+57, y+39, w-72, 56, 12, false, p.muted, "Cooldown expiry comes from InstaBox (cooldownUntil or a machine_cooldown retry-after response). The 120-minute figure is an initial Free-plan run cap, not a fixed timer; provider limits can grow with actual use up to 480 minutes.")
	y += 117
	a.roundBox(x, y, w, 57, 8, p.panel, p.edge)
	a.glyphCentered(x+8, y+5, 30, 48, 20, 0xE946, p.amber)
	a.note(x+44, y+5, w-56, 48, 11, false, p.amber, "Compliance: no automatic resume API calls or repeated pause/resume cycles are issued to reset max runtime. Auto-connect is a one-shot SSH connection requested by you and launched only after the provider-reported cooldown ends.")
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
	start := a.listScroll(x, w, y, len(machines), 116)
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
		if m.AlwaysOn {
			label := "Always-on: ON (disable)"
			if m.AlwaysOnDryRun {
				label = "Always-on: DRY RUN (disable)"
			}
			a.button(x+13, y+78, 210, 29, label, true, func() {
				a.result(a.e.SetAlwaysOn(m.ID, false), "Always-on disabled")
			})
			dryLabel := "Switch to dry run"
			if m.AlwaysOnDryRun {
				dryLabel = "Switch to live"
			}
			a.button(x+229, y+78, 150, 29, dryLabel, false, func() {
				a.result(a.e.SetAlwaysOnDryRun(m.ID, !m.AlwaysOnDryRun), "Always-on mode changed")
			})
		} else if !m.Demo {
			a.button(x+13, y+78, 190, 29, "Mark always-on", false, func() {
				a.ask("Keep "+m.Name+" running? When InstaBox pauses it at its maximum runtime, the app waits for the provider-reported cooldown to end, then sends a single Resume request (at most every 5 minutes, disabled after 3 attempts that do not reach RUNNING). It never resumes during a cooldown, never pauses/resumes to extend a run and never sends pings or artificial activity.", func() {
					a.result(a.e.SetAlwaysOn(m.ID, true), "Always-on enabled")
				})
			})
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

func (a *UI) createAutomationTemplate(m core.Machine, template core.ScheduleTemplate) {
	preview, err := a.e.PreviewSchedule(m.ID, template.Action, template.Recurrence, template.TimeZone, template.LocalTime, template.Weekdays, time.Now().UTC())
	if err != nil {
		a.notice = "Template preview failed: " + err.Error()
		return
	}
	if !preview.Eligible {
		a.notice = "Template blocked by safety checks: " + strings.Join(preview.Reasons, " · ")
		return
	}
	prompt := fmt.Sprintf("Template preview: %s · %s · %s · %s at %s %s · Next run %s. Create this saved schedule? It will be revalidated against provider state, cooldown and workspace limits at run time.", template.Name, preview.Workspace, preview.MachineName, template.Action, template.LocalTime, template.TimeZone, preview.NextRun.Local().Format("2006-01-02 15:04 MST"))
	a.ask(prompt, func() {
		err := a.e.ScheduleRecurringNamed(m.ID, template.Action, template.Recurrence, template.TimeZone, template.LocalTime, template.Weekdays, template.Name, template.ID)
		a.result(err, "Created automation template schedule: "+template.Name)
	})
}

func (a *UI) tasks(s core.State, x, y, w int) {
	p := a.palette
	active, paused, completed, failed, missed := 0, 0, 0, 0, 0
	for _, task := range s.Tasks {
		if task.Enabled {
			if task.Paused {
				paused++
			} else {
				active++
			}
		} else {
			completed++
		}
		missed += task.MissedRuns
		if strings.Contains(strings.ToUpper(task.LastResult), "FAILED") || strings.Contains(strings.ToUpper(task.LastResult), "NOT SUBMITTED") || strings.Contains(strings.ToUpper(task.LastResult), "INTERRUPTED") {
			failed++
		}
	}
	metrics := []struct {
		label, value string
		color        uint32
	}{
		{"ACTIVE", fmt.Sprint(active), p.green},
		{"PAUSED", fmt.Sprint(paused), p.amber},
		{"COMPLETED", fmt.Sprint(completed), p.muted},
		{"NEEDS REVIEW", fmt.Sprintf("%d / %d missed", failed, missed), p.red},
	}
	cw := (w - 30) / 4
	for i, item := range metrics {
		xx := x + i*(cw+10)
		a.panel(xx, y, cw, 50)
		a.text(xx+10, y+3, cw-20, 16, 9, true, p.muted, item.label)
		a.text(xx+10, y+19, cw-20, 27, 18, true, item.color, item.value)
	}
	y += 58
	pauseLabel := "GLOBAL AUTOMATION · ACTIVE"
	pauseColor := p.green
	if s.AutomationPaused {
		pauseLabel, pauseColor = "GLOBAL AUTOMATION · PAUSED", p.amber
	}
	historyW := 108
	historyX := x + w - historyW
	pauseW := min(232, max(170, w-historyW-24))
	a.button(x, y, pauseW, 30, pauseLabel, s.AutomationPaused, func() {
		next := !s.AutomationPaused
		if err := a.e.SetAutomationPaused(next); err != nil {
			a.notice = err.Error()
		} else if next {
			a.notice = "All schedules paused. Already-submitted provider operations are not cancelled."
		} else {
			a.notice = "Automation resumed. Due schedules will be revalidated; missed runs are skipped, not replayed."
		}
	})
	descX := x + pauseW + 10
	descW := max(0, historyX-descX-8)
	a.text(descX, y, descW, 30, 10, false, pauseColor, "Per-schedule pause is reversible. Global pause blocks new scheduled dispatches.")
	a.button(historyX, y, historyW, 30, "View history", false, func() { a.page = "Automation history"; a.scroll = 0; a.automationSearch = "" })
	y += 38

	// Built-in reusable presets. Every use still requires a preview and explicit confirmation.
	a.text(x, y, w, 20, 14, true, p.fg, "Reusable templates")
	a.text(x, y+19, w, 18, 9, false, p.muted, "Presets create saved schedules only; every use requires preview and confirmation.")
	y += 38
	m, hasMachine := core.Find(s, a.selected)
	machineReady := hasMachine && !m.Demo && !m.Uncertain
	templates := core.BuiltInScheduleTemplates()
	gap := 10
	cols := 2
	bw := (w - gap) / cols
	for i, template := range templates {
		col, row := i%cols, i/cols
		bx, by := x+col*(bw+gap), y+row*58
		a.panel(bx, by, bw, 48)
		a.text(bx+10, by+4, bw-150, 18, 11, true, p.fg, template.Name)
		a.text(bx+10, by+24, bw-150, 18, 9, false, p.muted, template.Description)
		label := "Use template"
		if !machineReady {
			label = "Select VPS"
		}
		a.button(bx+bw-136, by+8, 126, 32, label, false, func() {
			if !machineReady {
				a.notice = "Select a synchronized, provider-backed machine in All machines before using an automation template."
				return
			}
			a.createAutomationTemplate(m, template)
		})
	}
	y += 124

	// Advanced custom schedule builder.
	if machineReady {
		panelH := 186
		a.panel(x, y, w, panelH)
		a.text(x+14, y+7, w-28, 24, 15, true, p.fg, "Custom schedule · "+m.Name)
		compact := w < 760
		if compact {
			fieldW := (w - 48) / 3
			a.input(x+14, y+28, fieldW, "LOCAL TIME", a.scheduleTime, "scheduleTime")
			a.input(x+24+fieldW, y+28, fieldW, "IANA TIME ZONE", a.scheduleZone, "scheduleZone")
			a.input(x+34+fieldW*2, y+28, fieldW, "WEEKDAYS", a.scheduleDays, "scheduleDays")
		} else {
			a.input(x+14, y+28, 112, "LOCAL TIME HH:MM", a.scheduleTime, "scheduleTime")
			a.input(x+140, y+28, 210, "IANA TIME ZONE", a.scheduleZone, "scheduleZone")
			a.input(x+364, y+28, 190, "WEEKDAYS (WEEKLY)", a.scheduleDays, "scheduleDays")
		}
		schedule := func(action, recurrence string, days []time.Weekday) {
			preview, previewErr := a.e.PreviewSchedule(m.ID, action, recurrence, a.scheduleZone, a.scheduleTime, days, time.Now().UTC())
			if previewErr != nil {
				a.notice = "Schedule preview failed: " + previewErr.Error()
				return
			}
			if !preview.Eligible {
				a.notice = "Schedule blocked by safety checks: " + strings.Join(preview.Reasons, " · ")
				return
			}
			name := "Custom " + strings.ToLower(recurrence) + " " + strings.ToLower(action)
			prompt := fmt.Sprintf("Preview: %s · %s · %s · Next run %s. Create this custom schedule?", preview.Workspace, preview.MachineName, preview.Action, preview.NextRun.Local().Format("2006-01-02 15:04:05 MST"))
			if recurrence == "WEEKLY" {
				prompt += " · Days: " + a.scheduleDays
			}
			a.ask(prompt, func() {
				a.result(a.e.ScheduleRecurringNamed(m.ID, action, recurrence, a.scheduleZone, a.scheduleTime, days, name, ""), name+" schedule created")
			})
		}
		oneTime := func(action string) {
			at := time.Now().Add(time.Minute)
			preview, err := a.e.PreviewOneTimeSchedule(m.ID, action, at, time.Now())
			if err != nil {
				a.notice = err.Error()
				return
			}
			if !preview.Eligible {
				a.notice = "Preview blocked: " + strings.Join(preview.Reasons, " · ")
				return
			}
			name := "One-time " + strings.ToLower(action)
			prompt := fmt.Sprintf("Preview: %s · %s at %s. Create this one-time schedule? Provider runtime and cooldown limits still apply.", action, m.Name, at.Local().Format("15:04:05 MST"))
			a.ask(prompt, func() {
				a.result(a.e.ScheduleNamed(m.ID, action, at, name), "One-time "+strings.ToLower(action)+" scheduled")
			})
		}
		oneTimeY := y + 96
		oneTimeW := (w - 42) / 2
		a.button(x+14, oneTimeY, oneTimeW, 30, "Pause in 1 minute", false, func() { oneTime("Pause") })
		a.button(x+28+oneTimeW, oneTimeY, oneTimeW, 30, "Resume in 1 minute", false, func() { oneTime("Resume") })
		repeatY := y + 132
		repeatW := (w - 48) / 4
		gap := 6
		a.button(x+14, repeatY, repeatW, 30, "Daily pause", true, func() { schedule("Pause", "DAILY", nil) })
		a.button(x+14+repeatW+gap, repeatY, repeatW, 30, "Daily resume", false, func() { schedule("Resume", "DAILY", nil) })
		a.button(x+14+2*(repeatW+gap), repeatY, repeatW, 30, "Weekly pause", false, func() {
			days, err := core.ParseWeekdays(a.scheduleDays)
			if err != nil {
				a.notice = err.Error()
				return
			}
			schedule("Pause", "WEEKLY", days)
		})
		a.button(x+14+3*(repeatW+gap), repeatY, repeatW, 30, "Weekly resume", false, func() {
			days, err := core.ParseWeekdays(a.scheduleDays)
			if err != nil {
				a.notice = err.Error()
				return
			}
			schedule("Resume", "WEEKLY", days)
		})
		a.text(x+14, y+166, w-28, 16, 8, false, p.amber, "Every run rechecks provider state, workspace access, cooldown and pending operations. No catch-up replay.")
		y += 194
	} else {
		a.panel(x, y, w, 56)
		a.text(x+14, y+6, w-28, 46, 11, false, p.muted, "Select a synchronized, provider-backed machine from All machines to create automation schedules. Uncertain or demo machines cannot receive live schedules.")
		y += 64
	}

	a.text(x, y, w, 24, 15, true, p.fg, "Saved schedules")
	y += 28
	if len(s.Tasks) == 0 {
		a.panel(x, y, w, 74)
		a.text(x+14, y+8, w-28, 25, 14, true, p.fg, "No saved schedules yet")
		a.text(x+14, y+36, w-28, 28, 11, false, p.muted, "Use a reusable template or create a custom one-time, daily or weekly schedule.")
		return
	}
	tasks := append([]core.Task(nil), s.Tasks...)
	sort.SliceStable(tasks, func(i, j int) bool {
		if tasks[i].Enabled != tasks[j].Enabled {
			return tasks[i].Enabled
		}
		if tasks[i].Paused != tasks[j].Paused {
			return !tasks[i].Paused
		}
		return tasks[i].At.Before(tasks[j].At)
	})
	start := a.listScroll(x, w, y, len(tasks), 78)
	for _, task := range tasks[start:] {
		if y+72 > a.h-34 {
			break
		}
		mName := task.Machine
		if machine, ok := core.Find(s, task.Machine); ok {
			mName = machine.Name
		}
		name := task.Name
		if name == "" {
			name = strings.ToUpper(task.Recurrence) + " " + strings.ToLower(task.Action)
		}
		recurrence := task.Recurrence
		if recurrence == "" {
			recurrence = "ONCE"
		}
		detail := recurrence + " · Next: " + task.At.Local().Format("2006-01-02 15:04 MST") + " · " + mName
		if recurrence == "DAILY" || recurrence == "WEEKLY" {
			detail = recurrence + " · " + task.LocalTime + " " + task.TimeZone + " · Next: " + task.At.Local().Format("2006-01-02 15:04 MST") + " · " + mName
		}
		if recurrence == "WEEKLY" {
			detail += " · " + core.FormatWeekdays(task.Weekdays)
		}
		status, color := "ACTIVE", p.green
		if !task.Enabled {
			status, color = "COMPLETED / CANCELLED", p.muted
		} else if task.Dispatching {
			status, color = "DISPATCHING", p.accent
		} else if task.Paused {
			status, color = "PAUSED", p.amber
		}
		last := "No run recorded"
		if task.LastResult != "" {
			last = task.LastResult
			if !task.LastAttemptAt.IsZero() {
				last += " · " + task.LastAttemptAt.Local().Format("01/02 15:04")
			}
		}
		if task.MissedRuns > 0 {
			last += fmt.Sprintf(" · Missed: %d", task.MissedRuns)
		}
		a.panel(x, y, w, 68)
		a.text(x+10, y+3, w-214, 20, 12, true, p.fg, name+" · "+task.Action)
		a.text(x+10, y+23, w-214, 18, 9, false, p.muted, detail)
		lastColor := p.muted
		if strings.Contains(strings.ToUpper(task.LastResult), "FAILED") || strings.Contains(strings.ToUpper(task.LastResult), "NOT SUBMITTED") || strings.Contains(strings.ToUpper(task.LastResult), "INTERRUPTED") {
			lastColor = p.red
		} else if strings.Contains(strings.ToUpper(task.LastResult), "MISSED") || strings.Contains(strings.ToUpper(task.LastResult), "SKIPPED") {
			lastColor = p.amber
		} else if strings.Contains(strings.ToUpper(task.LastResult), "SUCCEEDED") {
			lastColor = p.green
		}
		a.text(x+10, y+42, w-214, 20, 9, false, lastColor, last)
		a.text(x+w-196, y+42, 184, 20, 9, true, color, status)
		if task.Enabled && !task.Dispatching {
			label := "Pause"
			if task.Paused {
				label = "Resume"
			}
			a.button(x+w-196, y+7, 84, 29, label, task.Paused, func() { a.result(a.e.SetTaskPaused(task.ID, !task.Paused), "Schedule state updated") })
			a.button(x+w-104, y+7, 92, 29, "Cancel", false, func() {
				a.ask("Cancel the saved schedule '"+name+"'? This will not cancel any provider operation already submitted.", func() { a.result(a.e.Cancel(task.ID), "Schedule cancelled") })
			})
		}
		y += 74
	}
}

func (a *UI) automationHistory(s core.State, x, y, w int) {
	p := a.palette
	filtered := make([]core.Event, 0, len(s.Events))
	q := strings.ToLower(strings.TrimSpace(a.automationSearch))
	for _, ev := range s.Events {
		isAutomation := ev.TaskID != "" || strings.Contains(strings.ToLower(ev.Action), "schedule") || strings.Contains(strings.ToLower(ev.Action), "automation")
		if !isAutomation {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(ev.Machine+" "+ev.Action+" "+ev.Result+" "+ev.TaskID), q) {
			continue
		}
		filtered = append(filtered, ev)
	}
	active, paused, failures, missed := 0, 0, 0, 0
	for _, task := range s.Tasks {
		if task.Enabled {
			if task.Paused {
				paused++
			} else {
				active++
			}
		}
		if strings.Contains(strings.ToUpper(task.LastResult), "FAILED") || strings.Contains(strings.ToUpper(task.LastResult), "NOT SUBMITTED") || strings.Contains(strings.ToUpper(task.LastResult), "INTERRUPTED") {
			failures++
		}
		missed += task.MissedRuns
	}
	cards := []struct {
		label, value string
		color        uint32
	}{{"ACTIVE", fmt.Sprint(active), p.green}, {"PAUSED", fmt.Sprint(paused), p.amber}, {"NEEDS REVIEW", fmt.Sprint(failures), p.red}, {"MISSED RUNS", fmt.Sprint(missed), p.muted}}
	cw := (w - 30) / 4
	for i, card := range cards {
		bx := x + i*(cw+10)
		a.panel(bx, y, cw, 56)
		a.text(bx+10, y+4, cw-20, 17, 9, true, p.muted, card.label)
		a.text(bx+10, y+21, cw-20, 28, 18, true, card.color, card.value)
	}
	y += 66
	a.input(x, y, max(220, w-250), "FILTER BY VPS, TASK, ACTION OR RESULT", a.automationSearch, "automationSearch")
	a.button(x+w-166, y+26, 154, 34, "Export history CSV", false, func() {
		path := filepath.Join(a.dir, "automation-history-"+time.Now().Format("20060102-150405")+".csv")
		f, err := os.Create(path)
		if err == nil {
			writer := csv.NewWriter(f)
			err = writer.Write([]string{"timestamp_utc", "task_id", "machine", "action", "result"})
			for _, ev := range filtered {
				if err != nil {
					break
				}
				err = writer.Write([]string{ev.At.UTC().Format(time.RFC3339), ev.TaskID, ev.Machine, ev.Action, ev.Result})
			}
			writer.Flush()
			if err == nil {
				err = writer.Error()
			}
			if closeErr := f.Close(); err == nil {
				err = closeErr
			}
		}
		a.result(err, "Exported redacted automation history: "+path)
	})
	y += 98
	a.text(x, y, w, 24, 14, true, p.fg, fmt.Sprintf("Execution history · %d matching events · latest first", len(filtered)))
	y += 30
	if len(filtered) == 0 {
		a.panel(x, y, w, 72)
		a.text(x+14, y+8, w-28, 25, 14, true, p.fg, "No automation events found")
		a.text(x+14, y+36, w-28, 28, 11, false, p.muted, "Schedule creation, pause/resume, dispatch, missed-run and final operation results will appear here.")
		return
	}
	start := a.listScroll(x, w, y, len(filtered), 58)
	for _, ev := range filtered[start:] {
		if y+54 > a.h-34 {
			break
		}
		a.panel(x, y, w, 52)
		when := ev.At.Local().Format("2006-01-02 15:04:05 MST")
		a.text(x+10, y+2, 148, 48, 9, false, p.muted, when)
		name := ev.Machine
		if taskID := ev.TaskID; taskID != "" && len(taskID) > 10 {
			name += " · #" + taskID[:8]
		}
		a.text(x+164, y+2, w/3, 48, 10, true, p.fg, name+" / "+ev.Action)
		color := p.green
		resultUpper := strings.ToUpper(ev.Result)
		if strings.Contains(resultUpper, "FAILED") || strings.Contains(resultUpper, "NOT SUBMITTED") || strings.Contains(resultUpper, "INTERRUPTED") {
			color = p.red
		} else if strings.Contains(resultUpper, "MISSED") || strings.Contains(resultUpper, "SKIPPED") || strings.Contains(resultUpper, "PAUSED") {
			color = p.amber
		} else if strings.Contains(resultUpper, "QUEUED") || strings.Contains(resultUpper, "PENDING") {
			color = p.accent
		}
		a.text(x+w/2+100, y+2, w/2-110, 48, 10, false, color, ev.Result)
		y += 56
	}
}

func (a *UI) operations(s core.State, x, y, w int) {
	p := a.palette
	now := time.Now()
	a.text(x, y, w, 34, 13, false, p.muted, "Read-only recovery guidance for provider lifecycle operations · ambiguous requests are never replayed")
	y += 38
	ops := append([]core.Operation(nil), s.Operations...)
	sort.Slice(ops, func(i, j int) bool { return ops[i].UpdatedAt.After(ops[j].UpdatedAt) })
	counts := map[string]int{"ALL": len(ops)}
	for _, op := range ops {
		insight := opinsights.Analyze(op, now)
		state := strings.ToUpper(strings.TrimSpace(op.State))
		if insight.NeedsAttention {
			counts["ATTENTION"]++
		}
		switch state {
		case "QUEUED", "VALIDATING", "SUBMITTING", "SUBMITTED", "WAITING_FOR_PROVIDER", "VERIFYING", "RECONCILING":
			counts["ACTIVE"]++
		case "FAILED":
			counts["FAILED"]++
		case "SUCCEEDED":
			counts["DONE"]++
		}
	}
	if a.operationFilter == "" {
		a.operationFilter = "ALL"
	}
	filters := []struct{ key, label string }{
		{"ALL", fmt.Sprintf("All %d", counts["ALL"])},
		{"ATTENTION", fmt.Sprintf("Review %d", counts["ATTENTION"])},
		{"ACTIVE", fmt.Sprintf("Active %d", counts["ACTIVE"])},
		{"FAILED", fmt.Sprintf("Failed %d", counts["FAILED"])},
		{"DONE", fmt.Sprintf("Done %d", counts["DONE"])},
	}
	gap := 7
	buttonW := (w - gap*4) / len(filters)
	for i, f := range filters {
		bx := x + i*(buttonW+gap)
		a.button(bx, y, buttonW, 30, f.label, a.operationFilter == f.key, func(key string) func() {
			return func() { a.operationFilter = key; a.scroll = 0 }
		}(f.key))
	}
	y += 38
	searchW := max(180, w-116)
	a.input(x, y, searchW, "SEARCH VPS, ACTION, ERROR OR GUIDANCE", a.operationSearch, "operationSearch")
	a.button(x+searchW+10, y+26, max(88, w-searchW-10), 36, "Clear", false, func() { a.operationSearch = ""; a.scroll = 0 })
	y += 70

	filtered := make([]core.Operation, 0, len(ops))
	needle := strings.ToLower(strings.TrimSpace(a.operationSearch))
	for _, op := range ops {
		insight := opinsights.Analyze(op, now)
		state := strings.ToUpper(strings.TrimSpace(op.State))
		match := true
		switch a.operationFilter {
		case "ATTENTION":
			match = insight.NeedsAttention
		case "ACTIVE":
			switch state {
			case "QUEUED", "VALIDATING", "SUBMITTING", "SUBMITTED", "WAITING_FOR_PROVIDER", "VERIFYING", "RECONCILING":
				match = true
			default:
				match = false
			}
		case "FAILED":
			match = state == "FAILED"
		case "DONE":
			match = state == "SUCCEEDED"
		}
		if !match {
			continue
		}
		m, _ := core.Find(s, op.MachineID)
		searchText := strings.ToLower(strings.Join([]string{m.Name, op.Action, op.State, op.Error, insight.Category, insight.Summary, insight.NextStep}, " "))
		if needle != "" && !strings.Contains(searchText, needle) {
			continue
		}
		filtered = append(filtered, op)
	}
	if len(filtered) == 0 {
		a.panel(x, y, w, 84)
		message := "No lifecycle operations yet. Select a live VPS and choose Pause or Resume to create an operation."
		if len(ops) > 0 {
			message = "No operations match this filter or search. Clear the search or choose another status filter."
		}
		a.text(x+14, y+8, w-28, 68, 13, false, p.muted, message)
		return
	}
	const cardH = 136
	start := a.listScroll(x, w, y, len(filtered), cardH)
	for _, op := range filtered[start:] {
		if y+cardH > a.h-34 {
			break
		}
		insight := opinsights.Analyze(op, now)
		a.panel(x, y, w, cardH-6)
		m, _ := core.Find(s, op.MachineID)
		name := m.Name
		if name == "" {
			name = op.ProviderMachineID
		}
		if name == "" {
			name = "Unknown VPS"
		}
		a.text(x+12, y+3, w/2-20, 23, 13, true, p.fg, name+" · "+op.Action)
		severityColor := p.accent
		switch insight.Severity {
		case "SUCCESS":
			severityColor = p.green
		case "WARNING":
			severityColor = p.amber
		case "ERROR":
			severityColor = p.red
		}
		a.text(x+w/2, y+3, w/2-14, 23, 11, true, severityColor, insight.Category)
		a.text(x+12, y+27, w-24, 20, 10, false, p.muted, insight.Summary)
		a.text(x+12, y+48, w-24, 28, 10, false, p.fg, "Next: "+insight.NextStep)
		providerRef := "not yet received"
		if op.ProviderID != "" {
			providerRef = op.ProviderID
		}
		a.text(x+12, y+77, w-24, 17, 9, false, p.muted, "Provider ID: "+providerRef+" · Updated "+op.UpdatedAt.Local().Format("2006-01-02 15:04:05 MST"))
		if op.Error != "" {
			a.text(x+12, y+94, w-260, 17, 9, false, p.amber, "Detail: "+op.Error)
		}
		if insight.CanCheckStatus {
			buttonW := 112
			a.button(x+w-buttonW-12, y+99, buttonW, 27, "Check status", false, func(id string) func() {
				return func() {
					a.result(a.e.ReconcileOperation(id), "Read-only provider reconciliation started. No pause/resume request will be replayed.")
				}
			}(op.ID))
			if op.ProviderID == "" && (op.State == "INTERRUPTED" || op.State == "RECONCILIATION_REQUIRED") {
				a.button(x+w-252, y+99, 126, 27, "Close as not applied", false, func(id string) func() {
					return func() {
						a.ask("This makes a fresh provider machine read. The operation can only be closed as NOT APPLIED if the VPS still has its original state and the provider exposes no active operation ID. No lifecycle request will be sent.", func() {
							a.result(a.e.ResolveOperation(id, "NOT_APPLIED"), "Ambiguous operation closed after provider verification. Create any new action separately.")
						})
					}
				}(op.ID))
			}
		}
		y += cardH
	}
}

func (a *UI) events(s core.State, x, y, w int) {
	p := a.palette
	a.text(x, y, w, 30, 14, false, p.muted, "Persistent activity and audit events · latest first")
	a.input(x, y+30, w/2, "Filter by VPS, account, action or result", a.query, "search")
	a.button(x+w/2+10, y+56, 105, 30, "Clear filter", false, func() { a.query = "" })
	a.button(x+w-190, y+56, 190, 30, "Clear activity log…", false, func() {
		if len(s.Events) == 0 {
			a.notice = "The activity log is already empty."
			return
		}
		a.ask(fmt.Sprintf("Delete all %d activity entries from the database? This cannot be undone.", len(s.Events)), func() {
			a.result(a.e.ClearEvents(), "Activity log cleared")
		})
	})
	y += 98
	filtered := make([]core.Event, 0, len(s.Events))
	for _, ev := range s.Events {
		if strings.Contains(strings.ToLower(ev.Machine+" "+ev.Action+" "+ev.Result), strings.ToLower(a.query)) {
			filtered = append(filtered, ev)
		}
	}
	if len(filtered) == 0 {
		a.text(x+4, y, w-8, 26, 12, false, p.muted, "No activity recorded.")
		return
	}
	start := a.listScroll(x, w, y, len(filtered), 42)
	for _, ev := range filtered[start:] {
		if y+40 > a.h-34 {
			break
		}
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
	nameW := max(200, w*28/100)
	cw := (w - nameW) / 5
	colX := func(i int) int { // column 0 is the wide machine-name column
		if i == 0 {
			return x
		}
		return x + nameW + (i-1)*cw
	}
	for i, c := range cols {
		cwid := cw
		if i == 0 {
			cwid = nameW
		}
		a.text(colX(i)+5, y, cwid-10, 28, 11, false, p.muted, c)
	}
	y += 30
	ms := core.Filter(s, "", "ALL", a.live)
	start := a.listScroll(x, w, y, len(ms), 38)
	for _, m := range ms[start:] {
		if y+36 > a.h-34 {
			break
		}
		a.panel(x, y, w, 36)
		a.text(x+5, y, nameW-10, 36, 12, true, p.fg, m.Name)
		for i, t := range []time.Time{core.Today(now), now.Add(-24 * time.Hour), now.Add(-7 * 24 * time.Hour), now.Add(-30 * 24 * time.Hour), time.Time{}} {
			a.text(colX(i+1)+5, y, cw-10, 36, 11, false, p.fg, runtimeOrDash(a.e.RuntimeTotal(m.ID, t, now)))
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
	bundle := portable.Bundle{Format: portable.Format, Schema: portable.Schema, AppVersion: core.Version, CreatedAt: time.Now().UTC(), Snapshot: snapshot, UI: portable.UISettings{Scale: a.userScale, NotificationsEnabled: a.notificationsEnabled, StartupEnabled: a.startAtLogin, StartMinimized: a.startMinimizedAtLogin, AutomaticDatabaseBackups: a.backupPolicy.Enabled, DatabaseBackupIntervalHours: a.backupPolicy.IntervalHours, DatabaseBackupRetention: a.backupPolicy.Retention}}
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
		safetyBundle := portable.Bundle{Format: portable.Format, Schema: portable.Schema, AppVersion: core.Version, CreatedAt: time.Now().UTC(), Snapshot: safetySnapshot, UI: portable.UISettings{Scale: a.userScale, NotificationsEnabled: a.notificationsEnabled, StartupEnabled: a.startAtLogin, StartMinimized: a.startMinimizedAtLogin, AutomaticDatabaseBackups: a.backupPolicy.Enabled, DatabaseBackupIntervalHours: a.backupPolicy.IntervalHours, DatabaseBackupRetention: a.backupPolicy.Retention}}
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
		if safetyErr = a.e.VerifyBackup(safetyDB); safetyErr != nil {
			a.result(fmt.Errorf("SQLite safety backup failed verification; import cancelled: %w", safetyErr), "Encrypted safety backup retained: "+safetyFull)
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
		backupPolicy := appmanage.DefaultPolicy()
		if bundle.UI.AutomaticDatabaseBackups {
			interval := bundle.UI.DatabaseBackupIntervalHours
			retention := bundle.UI.DatabaseBackupRetention
			if interval == 0 {
				interval = 24
			}
			if retention == 0 {
				retention = 7
			}
			backupPolicy, err = appmanage.Configure(backupPolicy, true, interval, retention, time.Now().UTC())
			if err != nil {
				a.notice = "Migration restored, but automatic backup policy was invalid: " + err.Error()
			}
		}
		if err := a.persistBackupPolicy(backupPolicy); err != nil {
			a.notice = "Migration restored, but automatic backup policy could not be saved: " + err.Error()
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
	a.note(x+190, y+32, w-190, 38, 11, false, p.muted, "Pause/resume controls are available every session and after restore. Manual actions still require confirmation; interrupted operations are reconciled read-only and never replayed automatically.")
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
		a.button(x+252, y+65, 250, 38, "Create database-only backup", true, func() {
			path := filepath.Join(a.dir, "backup-"+time.Now().Format("20060102-150405")+".sqlite3")
			err := bs.Backup(path)
			if err == nil {
				err = a.e.VerifyBackup(path)
			}
			if err != nil {
				a.result(err, "Database backup was not verified; do not rely on it.")
			} else {
				a.backupCatalogLoadedAt = time.Time{}
				a.result(nil, "Database backup created and verified: "+path)
			}
		})
	}
	a.button(x+514, y+65, 260, 38, "Restore database-only backup", false, func() {
		path := chooseSQLiteFile(a.hwnd, a.dir)
		if path == "" {
			return
		}
		a.ask("Restore from "+path+"? This replaces the current local database. A safety backup of the current database will be created first. Pending operations must be reconciled. This database-only backup does not contain API keys; use Full migration backup to move accounts and SSH credentials to a new Windows installation.", func() {
			safety := filepath.Join(a.dir, "pre-restore-"+time.Now().Format("20060102-150405")+".sqlite3")
			if err := a.e.VerifyBackup(path); err != nil {
				a.result(err, "Selected database backup failed integrity verification; restore cancelled.")
				return
			}
			if err := a.e.Backup(safety); err != nil {
				a.result(err, "Could not create safety backup; restore cancelled.")
				return
			}
			if err := a.e.VerifyBackup(safety); err != nil {
				a.result(err, "Safety backup failed integrity verification; restore cancelled.")
				return
			}
			err := a.e.Restore(path)
			a.result(err, "Database restored. Safety backup: "+safety+". Live provider states will be reconciled before further actions.")
			if err == nil {
				a.backupCatalogLoadedAt = time.Time{}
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
	a.note(x, y+30, w, 42, 12, false, p.muted, "Includes accounts, API keys, VPS settings, SSH keys, schedules, runtime history, theme, display, notifications, startup and automatic backup policy. Short-lived SSH certificates are reissued after import.")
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
	a.note(x, y+83, w, 42, 12, false, p.muted, "Uses the current Windows user's Startup registry entry; no administrator permission is required. Live lifecycle controls are enabled on every launch, but interrupted operations are only reconciled read-only. Keep the EXE at the same path or toggle startup off/on after moving it.")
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
	a.note(x, y+34, w, 40, 12, false, p.muted, "API keys are stored in Windows Credential Manager and are not written to the SQLite database. Live lifecycle writes require explicit session-level enablement and per-operation confirmation. Runtime uses observation-bounded intervals and excludes unresolved monitoring gaps; no authoritative provider run-start timestamp is assumed.")
	a.note(x, y+80, w, 45, 12, false, p.amber, "Signed update manifests are verified with a pinned Ed25519 public key. Optional Windows service and authenticated Named Pipe IPC remain deferred from v1.0.0.")
}

func desktopDimensions(m core.Machine) (string, string) {
	width, height := m.DesktopWidth, m.DesktopHeight
	if width < core.DesktopMinWidth || width > core.DesktopMaxWidth || height < core.DesktopMinHeight || height > core.DesktopMaxHeight {
		width, height = 1280, 800
	}
	return strconv.Itoa(width), strconv.Itoa(height)
}

func (a *UI) remoteDesktop(s core.State, x, y, w int) {
	p := a.palette
	a.text(x, y, w, 24, 12, false, p.muted, "Browser-based desktop through InstaBox's official APIs · no separate VNC server or public VNC port")
	y += 34

	machines := core.Filter(s, a.desktopSearch, "ALL", true)
	if a.desktopMachine == "" && len(machines) > 0 {
		a.desktopMachine = machines[0].ID
		a.desktopWidth, a.desktopHeight = desktopDimensions(machines[0])
	}
	a.input(x, y, min(360, w/2), "SEARCH VPS", a.desktopSearch, "desktopSearch")
	a.text(x+min(372, w/2+12), y+25, max(100, w-min(384, w/2+24)), 38, 11, false, p.muted, "Select a verified running VPS. The app will not wake or resume a paused machine.")
	y += 70
	listH := max(78, a.h-34-8-y-316)
	a.panel(x, y, w, listH)
	if len(machines) == 0 {
		a.text(x+14, y+10, w-28, listH-18, 12, false, p.muted, "No matching provider-backed VPS. Connect and synchronize an InstaBox workspace first.")
	} else {
		rowY := y + 6
		start := a.listScrollIn(x, w, y, listH, len(machines), 36)
		for _, machine := range machines[start:] {
			if rowY+34 > y+listH-4 {
				break
			}
			m := machine
			if m.ID == a.desktopMachine {
				a.roundBox(x+6, rowY, w-12, 32, 6, p.selected, p.selected)
			}
			a.glyphCentered(x+9, rowY, 28, 32, 16, 0xE964, p.accent)
			a.text(x+43, rowY, max(120, w/2-50), 32, 12, true, p.fg, m.Name)
			alias := "No SSH alias"
			if m.SSHAlias != "" {
				alias = "ssh " + m.SSHAlias
			}
			a.text(x+w/2, rowY, max(80, w/3-10), 32, 10, false, p.muted, alias)
			a.text(x+w-140, rowY, 128, 32, 10, true, a.color(m), displayMachineStatus(m))
			a.click(x+6, rowY, w-12, 32, func() {
				a.desktopMachine = m.ID
				a.desktopWidth, a.desktopHeight = desktopDimensions(m)
				a.desktopStatus = ""
				a.focus = ""
			})
			rowY += 36
		}
	}
	y += listH + 12

	selected, ok := core.Find(s, a.desktopMachine)
	if !ok || selected.Demo {
		a.panel(x, y, w, 100)
		a.text(x+14, y+12, w-28, 76, 12, false, p.muted, "Choose a real InstaBox VPS to configure its remote desktop.")
		return
	}

	a.panel(x, y, w, 176)
	a.text(x+14, y+8, w-28, 24, 16, true, p.fg, "Desktop dimensions")
	a.text(x+14, y+34, w-28, 24, 11, false, p.muted, "Changes the active VNC display mode and verifies the actual output · no VPS restart")
	presetY := y + 61
	presetW := min(118, (w-40)/4)
	presets := []struct{ label, width, height string }{{"1280 × 800", "1280", "800"}, {"1600 × 900", "1600", "900"}, {"1920 × 1080", "1920", "1080"}, {"2560 × 1440", "2560", "1440"}}
	for i, preset := range presets {
		px := x + 14 + i*(presetW+6)
		a.button(px, presetY, presetW, 30, preset.label, a.desktopWidth == preset.width && a.desktopHeight == preset.height, func() { a.desktopWidth, a.desktopHeight = preset.width, preset.height })
	}
	inputY := y + 98
	inputW := min(190, (w-42)/2)
	a.input(x+14, inputY, inputW, "CUSTOM WIDTH (PX)", a.desktopWidth, "desktopWidth")
	a.input(x+28+inputW, inputY, inputW, "CUSTOM HEIGHT (PX)", a.desktopHeight, "desktopHeight")
	y += 188

	width, widthErr := strconv.Atoi(strings.TrimSpace(a.desktopWidth))
	height, heightErr := strconv.Atoi(strings.TrimSpace(a.desktopHeight))
	dimensionsOK := widthErr == nil && heightErr == nil && width >= core.DesktopMinWidth && width <= core.DesktopMaxWidth && height >= core.DesktopMinHeight && height <= core.DesktopMaxHeight
	if !dimensionsOK {
		a.text(x+4, y, w-8, 28, 11, false, p.amber, "Enter a width from 800 to 2560 and a height from 600 to 1600 pixels.")
		y += 28
	}
	if selected.State != "RUNNING" || selected.Uncertain {
		a.text(x+4, y, w-8, 32, 11, false, p.amber, "Remote desktop requires a verified RUNNING VPS. Paused or uncertain machines are not started automatically.")
		y += 32
	}
	info := a.desktopManager.Info(selected.ID)
	if info.Active {
		expires := info.ExpiresAt.Local().Format("15:04:05 MST")
		status := "Remote-control link active · expires " + expires + " · auto-renewal runs 5 minutes before expiry"
		if info.Error != "" {
			status = info.Error
		}
		a.roundBox(x, y, w, 64, 8, p.panel, p.edge)
		a.glyphCentered(x+8, y, 28, 64, 17, 0xE73E, p.green)
		a.text(x+42, y, w-54, 30, 11, false, p.fg, status)
		if a.desktopStatus != "" {
			a.text(x+42, y+30, w-54, 30, 10, false, p.muted, a.desktopStatus)
		}
		y += 72
	} else if a.desktopStatus != "" {
		a.text(x+4, y, w-8, 34, 11, false, p.muted, a.desktopStatus)
		y += 36
	}

	if a.desktopBusy {
		a.button(x, y, 220, 38, "Opening remote desktop…", false, func() {})
	} else {
		a.button(x, y, 220, 38, "Open desktop viewer", true, func() {
			if !dimensionsOK {
				a.notice = "Desktop dimensions are outside the supported range."
				return
			}
			if selected.State != "RUNNING" || selected.Uncertain {
				a.notice = "The selected VPS must be verified RUNNING. No lifecycle request was sent."
				return
			}
			mid, requestedWidth, requestedHeight := selected.ID, width, height
			if err := a.e.SetDesktopDimensions(mid, requestedWidth, requestedHeight); err != nil {
				a.notice = "Could not save desktop dimensions: " + err.Error()
				return
			}
			a.desktopBusy = true
			go func() {
				var result string
				if closeErr := a.desktopManager.Close(mid); closeErr != nil {
					result = "Existing desktop link revocation failed: " + closeErr.Error()
				} else {
					session, err := a.e.StartRemoteDesktop(mid, requestedWidth, requestedHeight)
					if err != nil {
						result = ""
						payload, _ := json.Marshal(map[string]string{"error": err.Error()})
						select {
						case a.uiMsg <- "DESKTOP|" + string(payload):
						default:
						}
						return
					}
					viewerURL, err := a.desktopManager.Start(mid, desktopviewer.Stream{
						URL: session.Stream.URL, ExpiresAt: session.Stream.ExpiresAt,
						DisplayWidth: session.Status.Width, DisplayHeight: session.Status.Height,
						DisplayVerified: session.Status.ResizeApplied, DisplayError: session.Status.ResizeError,
					}, func() (desktopviewer.Stream, error) {
						stream, renewErr := a.e.RefreshRemoteDesktopStream(mid)
						if apiErr, ok := renewErr.(*core.APIError); ok && apiErr.RetryAfter > 0 {
							return desktopviewer.Stream{}, desktopviewer.RetryError{Err: renewErr, After: apiErr.RetryAfter}
						}
						return desktopviewer.Stream{URL: stream.URL, ExpiresAt: stream.ExpiresAt}, renewErr
					}, func() error { return a.e.RevokeRemoteDesktopStreams(mid) })
					if err == nil {
						err = openRemoteDesktopViewer(viewerURL)
					}
					if err != nil {
						_ = a.desktopManager.Close(mid)
						_ = a.e.RevokeRemoteDesktopStreams(mid)
						result = "Remote desktop viewer could not be opened: " + err.Error()
					} else {
						if session.Status.ResizeApplied && session.Status.Reported {
							result = fmt.Sprintf("Display resolution verified: %d×%d (requested %d×%d).", session.Status.Width, session.Status.Height, requestedWidth, requestedHeight)
						} else if session.Status.ResizeError != "" && session.Status.Reported {
							result = fmt.Sprintf("Active VNC output mismatch: actual %d×%d; requested %d×%d. %s", session.Status.Width, session.Status.Height, requestedWidth, requestedHeight, session.Status.ResizeError)
						} else if session.Status.ResizeError != "" {
							result = "Resolution could not be verified or applied: " + session.Status.ResizeError
						} else if session.Status.Reported {
							result = fmt.Sprintf("Provider reports desktop resolution %d×%d.", session.Status.Width, session.Status.Height)
						} else {
							result = fmt.Sprintf("Desktop viewer opened; requested resolution %d×%d but the actual display size was not reported.", requestedWidth, requestedHeight)
						}
					}
				}
				payload, _ := json.Marshal(map[string]string{"status": result, "error": func() string {
					if strings.HasPrefix(result, "Remote desktop viewer could not") || strings.HasPrefix(result, "Existing desktop") {
						return result
					}
					return ""
				}()})
				select {
				case a.uiMsg <- "DESKTOP|" + string(payload):
				default:
				}
			}()
		})
	}
	closeButtonWidth := min(208, max(150, w-232))
	a.button(x+232, y, closeButtonWidth, 38, "Close viewer & revoke links", false, func() {
		mid := selected.ID
		go func() {
			var err error
			if a.desktopManager.Info(mid).Active {
				err = a.desktopManager.Close(mid)
			} else {
				err = a.e.RevokeRemoteDesktopStreams(mid)
			}
			if err != nil {
				select {
				case a.uiMsg <- "Remote desktop close failed: " + err.Error():
				default:
				}
				return
			}
			select {
			case a.uiMsg <- "DESKTOP|" + `{"status":"Remote desktop viewer closed and provider links revoked."}`:
			default:
			}
		}()
	})
	if y+48 < a.h-34 {
		a.text(x+4, y+46, w-8, 34, 10, false, p.muted, "The viewer opens in a resizable window. Use its display-mode button to switch between windowed and full-screen without disconnecting; the provider link stays in memory and no API key is sent to the browser.")
	}
}

func openRemoteDesktopViewer(viewerURL string) error {
	candidates := []string{}
	if p, err := exec.LookPath("msedge.exe"); err == nil {
		candidates = append(candidates, p)
	}
	if p, err := exec.LookPath("chrome.exe"); err == nil {
		candidates = append(candidates, p)
	}
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
		if root := os.Getenv(env); root != "" {
			candidates = append(candidates,
				filepath.Join(root, "Microsoft", "Edge", "Application", "msedge.exe"),
				filepath.Join(root, "Google", "Chrome", "Application", "chrome.exe"),
			)
		}
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			if err := exec.Command(candidate, "--app="+viewerURL, "--new-window", "--window-size=1440,900", "--no-first-run").Start(); err == nil {
				return nil
			}
		}
	}
	if err := exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", viewerURL).Start(); err != nil {
		return fmt.Errorf("launch the default browser: %w", err)
	}
	return nil
}

func (a *UI) sshAliases(s core.State, x, y, w int) {
	p := a.palette
	a.panel(x, y, w, 92)
	a.glyphCentered(x+10, y+9, 42, 28, 28, 0xE756, p.accent)
	a.text(x+62, y+9, w-78, 28, 18, true, p.fg, "Connect with a short SSH name")
	a.text(x+62, y+39, w-78, 44, 12, false, p.muted, "Running machines get an alias from their name automatically (ssh machine-name), and certificates renew automatically when under 2 hours remain. Paused machines get theirs once they run. Use the buttons below only to rename an alias or force a refresh.")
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
	listH := max(84, a.h-34-8-y-192)
	a.panel(x, y, w, listH)
	rowY := y + 7
	start := a.listScrollIn(x, w, y, listH, len(ms), 38)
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
	if a.aliasFor != m.ID && a.focus != "sshAlias" {
		// The selection may have changed on another page; never keep another machine's alias text.
		a.aliasFor = m.ID
		if m.SSHAlias != "" {
			a.sshAlias = m.SSHAlias
		} else {
			a.sshAlias = sshconfig.SuggestAlias(m.Name)
		}
	}
	a.panel(x, y, w, 168)
	a.text(x+14, y+7, w-28, 25, 16, true, p.fg, "SSH alias · "+m.Name)
	a.input(x+14, y+35, min(340, w/2-25), "Local host alias", a.sshAlias, "sshAlias")
	a.text(x+w/2+8, y+35, w/2-22, 24, 12, false, p.muted, "After setup, connect from PowerShell with:")
	alias := strings.TrimSpace(a.sshAlias)
	if alias == "" {
		alias = sshconfig.SuggestAlias(m.Name)
	}
	a.roundBox(x+w/2+8, y+61, w/2-22, 36, 7, p.bg, p.edge)
	a.text(x+w/2+20, y+61, w/2-46, 36, 15, true, p.accent, "ssh "+alias)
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
			a.sshConnectionResult = nil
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

// statusChip draws a compact clickable pill used for "needs a look" counters.
func (a *UI) statusChip(x, y, w, h int, label string, color uint32, action func()) {
	if y < 0 || y+h > a.h {
		return
	}
	edge := color
	if len(a.focusables) == a.keyboardFocus {
		edge = a.palette.accent
	}
	a.roundBox(x, y, w, h, h/2, a.palette.panel, edge)
	a.box(x+12, y+h/2-3, 6, 6, color)
	a.text(x+26, y, w-32, h, 12, false, a.palette.fg, label)
	a.focusables = append(a.focusables, focusTarget{label: label, action: action})
	a.click(x, y, w, h, func() {
		a.focus = ""
		if action != nil {
			action()
		}
	})
}

// chipNoun is the short phrase shown after a count in an Overview issue chip.
func chipNoun(label string) string {
	switch label {
	case "STALE INVENTORY":
		return "stale"
	case "COOLDOWNS":
		return "in cooldown"
	case "MACHINES WITH OPS":
		return "with pending operations"
	case "SSH SETUP NEEDED":
		return "need SSH setup"
	}
	return strings.ToLower(label)
}

// runtimeOrDash shows "—" for no recorded runtime instead of "0h 00m 00s".
func runtimeOrDash(d time.Duration) string {
	if d < time.Second {
		return "—"
	}
	return core.Duration(d)
}

// note draws word-wrapped, top-aligned text. Use it for sentences that may be
// longer than one line; a.text truncates to a single line with an ellipsis.
func (a *UI) note(x, y, w, h, size int, bold bool, c uint32, str string) {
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
	call(u, "DrawTextW", a.dc, W(str), ^uintptr(0), P(unsafe.Pointer(&r)), 0x10|0x800|0x4000) // WORDBREAK | NOPREFIX | WORD_ELLIPSIS
	call(g, "SelectObject", a.dc, old)
}

type listRect struct {
	r   rect
	key string
}

// scrollRef returns the scroll offset for a list. The empty key is the page's
// own offset (a.scroll); other keys are independent lists on the same page.
func (a *UI) scrollRef(key string) *int {
	if key == "" {
		return &a.scroll
	}
	if a.listPos == nil {
		a.listPos = map[string]*int{}
	}
	if a.listPos[key] == nil {
		a.listPos[key] = new(int)
	}
	return a.listPos[key]
}

// listScroll returns the first visible row of a list that starts at y and has
// total rows of rowH each, and draws a scrollbar beside the list. Only lists
// get a scrollbar; the page header and filters stay where they are.
func (a *UI) listScroll(x, w, top, total, rowH int) int {
	return a.listScrollKeyed("", x, w, top, a.h-38-top, total, rowH)
}

// listScrollIn is listScroll for a list inside a fixed-height panel.
func (a *UI) listScrollIn(x, w, top, height, total, rowH int) int {
	return a.listScrollKeyed("", x, w, top, height, total, rowH)
}

// listScrollKeyed is the general form: key names an independent scroll offset
// so a page can hold more than one scrollable list.
func (a *UI) listScrollKeyed(key string, x, w, top, height, total, rowH int) int {
	pos := a.scrollRef(key)
	bottom := top + height
	a.listRects = append(a.listRects, listRect{rect{int32(a.px(x)), int32(a.px(top)), int32(a.px(x + w + 24)), int32(a.px(bottom))}, key})
	vis := max(1, (height-10)/rowH)
	if total <= vis {
		*pos = 0
		return 0
	}
	maxStart := total - vis
	start := min(max(0, *pos/rowH), maxStart)
	*pos = min(*pos, maxStart*rowH)
	p := a.palette
	trackX, trackH := x+w+6, bottom-top
	a.roundBox(trackX, top, 8, trackH, 4, p.panel, p.panel)
	thumbH := max(36, trackH*vis/total)
	thumbY := top + (trackH-thumbH)*start/maxStart
	a.roundBox(trackX, thumbY, 8, thumbH, 4, p.muted, p.muted)
	page := vis * rowH
	a.click(trackX-4, top, 16, max(0, thumbY-top), func() { *pos = max(0, *pos-page) })
	a.click(trackX-4, thumbY+thumbH, 16, max(0, top+trackH-thumbY-thumbH), func() { *pos = min(maxStart*rowH, *pos+page) })
	return start
}

// regionSuffix returns "  ·  Region: X", or nothing when the provider reported no region.
func regionSuffix(region string) string {
	if strings.TrimSpace(region) == "" {
		return ""
	}
	return "  ·  Region: " + strings.TrimSpace(region)
}
