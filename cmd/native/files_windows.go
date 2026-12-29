//go:build windows

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"instabox.local/controlcenter/internal/core"
	"instabox.local/controlcenter/internal/desktopviewer"
	"instabox.local/controlcenter/internal/filetransfer"
)

// fileState is the File transfer page's state.
type fileState struct {
	remoteDir  string // where uploads go on the VPS
	remotePath string // file to download from the VPS
	busy       bool
	log        []string
}

func (f *fileState) add(line string) {
	f.log = append([]string{time.Now().Format("15:04:05") + "  " + line}, f.log...)
	if len(f.log) > 40 {
		f.log = f.log[:40]
	}
}

func (a *UI) fileClientFor(m core.Machine) (filetransfer.Client, error) {
	if m.Demo {
		return filetransfer.Client{}, fmt.Errorf("file transfer is available only for real InstaBox machines")
	}
	if m.SSHAlias == "" {
		return filetransfer.Client{}, fmt.Errorf("%s has no SSH alias yet; the app creates one automatically, or set one under Connect > Aliases", m.Name)
	}
	return filetransfer.Client{Alias: m.SSHAlias, ConfigPath: a.sshConfigPath}, nil
}

// wireViewerFiles lets the remote desktop viewer's Files panel use the same
// transfer code as the File transfer page.
func (a *UI) wireViewerFiles() {
	a.desktopManager.SetFiles(func(mid string) (desktopviewer.FileTransfer, error) {
		s, _ := a.e.Snapshot()
		m, ok := core.Find(s, mid)
		if !ok {
			return nil, fmt.Errorf("VPS not found")
		}
		return a.fileClientFor(m)
	})
}

func (a *UI) postFiles(done bool, msg string) {
	kind := "busy"
	if done {
		kind = "done"
	}
	select {
	case a.uiMsg <- "FILES|" + kind + "|" + msg:
	default:
	}
}

func (a *UI) applyFilesMsg(msg string) {
	parts := strings.SplitN(msg, "|", 3)
	if len(parts) != 3 {
		return
	}
	a.files.busy = parts[1] == "busy"
	a.files.add(parts[2])
}

// uploadLocal sends dropped or chosen local files to the selected machine.
func (a *UI) uploadLocal(paths []string) {
	if a.files.busy {
		a.notice = "A transfer is already running."
		return
	}
	s, _ := a.e.Snapshot()
	m, ok := core.Find(s, a.selected)
	if !ok {
		a.notice = "Select a VPS on the File transfer page first."
		return
	}
	client, err := a.fileClientFor(m)
	if err != nil {
		a.notice = err.Error()
		return
	}
	dir := strings.TrimSpace(a.files.remoteDir)
	if dir == "" {
		dir = "~/Uploads"
	}
	a.files.busy = true
	a.files.add(fmt.Sprintf("Sending %d file(s) or folder(s) to %s:%s", len(paths), m.Name, dir))
	go func() {
		okCount := 0
		for i, p := range paths {
			a.postFiles(false, fmt.Sprintf("Uploading %s (%d of %d)…", filepath.Base(p), i+1, len(paths)))
			if err := client.UploadFile(context.Background(), dir, p); err != nil {
				a.postFiles(false, "Failed: "+filepath.Base(p)+" — "+err.Error())
				continue
			}
			okCount++
			a.postFiles(false, "Uploaded "+filepath.Base(p))
		}
		a.postFiles(true, fmt.Sprintf("Finished: %d of %d sent to %s", okCount, len(paths), dir))
	}()
}

func (a *UI) downloadRemote(m core.Machine) {
	if a.files.busy {
		a.notice = "A transfer is already running."
		return
	}
	client, err := a.fileClientFor(m)
	if err != nil {
		a.notice = err.Error()
		return
	}
	remote := strings.TrimSpace(a.files.remotePath)
	if remote == "" {
		a.notice = "Enter the path of a file on the VPS."
		return
	}
	dest := filepath.Join(os.Getenv("USERPROFILE"), "Downloads")
	a.files.busy = true
	a.files.add("Downloading " + remote + "…")
	go func() {
		saved, err := client.DownloadToDir(context.Background(), remote, dest)
		if err != nil {
			a.postFiles(true, "Download failed: "+err.Error())
			return
		}
		a.postFiles(true, "Saved to "+saved)
	}()
}

// handleDrop receives WM_DROPFILES from Explorer.
func (a *UI) handleDrop(hdrop uintptr) {
	shell := syscall.NewLazyDLL("shell32.dll")
	n := call(shell, "DragQueryFileW", hdrop, 0xFFFFFFFF, 0, 0)
	var paths []string
	for i := uintptr(0); i < n; i++ {
		l := call(shell, "DragQueryFileW", hdrop, i, 0, 0)
		buf := make([]uint16, l+1)
		call(shell, "DragQueryFileW", hdrop, i, uintptr(unsafe.Pointer(&buf[0])), l+1)
		paths = append(paths, syscall.UTF16ToString(buf))
	}
	call(shell, "DragFinish", hdrop)
	if len(paths) == 0 {
		return
	}
	if a.page != "File transfer" {
		a.page = "File transfer"
		a.scroll = 0
	}
	a.uploadLocal(paths)
}

func (a *UI) filesPage(s core.State, x, y, w int) {
	p := a.palette
	if a.files.remoteDir == "" {
		a.files.remoteDir = "~/Uploads"
	}
	machines := core.Filter(s, a.sshQuery, "ALL", true)
	var real []core.Machine
	for _, m := range machines {
		if !m.Demo {
			real = append(real, m)
		}
	}
	if a.selected == "" && len(real) > 0 {
		a.selected = real[0].ID
	}
	m, ok := core.Find(s, a.selected)
	bottom := a.h - 34 - 8

	colW := w*2/5 - 8
	rx := x + colW + 16
	rw := w - colW - 16

	// Left: pick the machine.
	a.text(x, y, colW, 24, 15, true, p.fg, fmt.Sprintf("Machine · %d", len(real)))
	ly := y + 30
	if len(real) == 0 {
		a.text(x+4, ly, colW-8, 44, 11, false, p.muted, "Connect and synchronize a workspace first.")
	} else {
		start := a.listScrollKeyed("filesMachines", x, colW, ly, bottom-ly, len(real), 42)
		for _, mm := range real[start:] {
			if ly+38 > bottom {
				break
			}
			mm := mm
			a.panel(x, ly, colW, 38)
			if mm.ID == a.selected {
				a.roundBox(x+2, ly+2, colW-4, 34, 6, p.selected, p.accent)
			}
			a.text(x+10, ly, colW-130, 38, 12, true, p.fg, mm.Name)
			alias := "no alias"
			if mm.SSHAlias != "" {
				alias = mm.SSHAlias
			}
			a.text(x+colW-120, ly, 112, 38, 10, false, p.muted, alias)
			a.click(x+2, ly+2, colW-4, 34, func() { a.selected = mm.ID })
			ly += 42
		}
	}

	// Right: upload and download.
	ry := y
	a.text(rx, ry, rw, 24, 15, true, p.fg, "Send files or folders to the VPS")
	ry += 30
	zoneH := 120
	a.roundBox(rx, ry, rw, zoneH, 10, p.panel, p.edge)
	label := "Drag files or folders from Explorer and drop them anywhere in this window"
	if a.files.busy {
		label = "Transfer in progress…"
	}
	a.text(rx+16, ry+28, rw-32, 28, 14, true, p.fg, label)
	target := "Select a VPS on the left"
	if ok {
		target = "Destination: " + m.Name + ":" + a.files.remoteDir
	}
	a.text(rx+16, ry+62, rw-32, 24, 11, false, p.muted, target)
	ry += zoneH + 12
	a.input(rx, ry, rw, "Save uploads in this folder on the VPS (created if missing)", a.files.remoteDir, "filesRemoteDir")
	ry += 72
	a.text(rx, ry, rw, 24, 15, true, p.fg, "Get a file or folder from the VPS")
	ry += 30
	a.input(rx, ry, rw-196, "Path of the file or folder on the VPS", a.files.remotePath, "filesRemotePath")
	a.button(rx+rw-184, ry+26, 184, 36, "Download to Downloads", true, func() {
		if ok {
			a.downloadRemote(m)
		}
	})
	ry += 76
	a.text(rx, ry, rw, 24, 15, true, p.fg, "Recent transfers")
	ry += 28
	if len(a.files.log) == 0 {
		a.text(rx+4, ry, rw-8, 24, 11, false, p.muted, "Nothing transferred yet. Folders are sent whole, with everything inside.")
		return
	}
	for _, line := range a.files.log {
		if ry+22 > bottom {
			break
		}
		col := p.muted
		if strings.Contains(line, "Failed") || strings.Contains(line, "failed") {
			col = p.red
		} else if strings.Contains(line, "Uploaded") || strings.Contains(line, "Saved to") {
			col = p.green
		}
		a.text(rx+4, ry, rw-8, 22, 11, false, col, line)
		ry += 24
	}
}
