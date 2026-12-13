// Package startup builds the per-user Windows logon command used to launch
// InstaBox Control Center. The Windows registry adapter lives in startup_windows.go.
package startup

import (
	"path/filepath"
	"strings"
)

// RunCommand returns a correctly quoted command for the Windows Run key.
// Windows paths cannot contain a quote character, so quoting the executable
// path is sufficient. The optional --tray flag starts the app minimized.
func RunCommand(executable string, minimized bool) string {
	path, err := filepath.Abs(executable)
	if err == nil {
		executable = path
	}
	command := `"` + executable + `"`
	if minimized {
		command += " --tray"
	}
	return command
}

// MatchCommand reports whether command targets this executable and whether
// it requests tray startup. Comparisons are case-insensitive on Windows.
func MatchCommand(command, executable string) (enabled, minimized bool) {
	command = strings.TrimSpace(command)
	want := RunCommand(executable, false)
	if strings.EqualFold(command, want) {
		return true, false
	}
	wantTray := RunCommand(executable, true)
	if strings.EqualFold(command, wantTray) {
		return true, true
	}
	return false, false
}
