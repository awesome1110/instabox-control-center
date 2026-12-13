package startup

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestRunCommandQuotesExecutablePath(t *testing.T) {
	path := filepath.Join("C:\\Users\\Example User\\AppData\\Local\\InstaBox Control Center.exe")
	got := RunCommand(path, false)
	if !strings.HasPrefix(got, `"`) || !strings.HasSuffix(got, `"`) || strings.Contains(got, `" --tray`) {
		t.Fatalf("unexpected startup command: %q", got)
	}
}

func TestRunCommandStartsInTrayWhenRequested(t *testing.T) {
	path := `C:\Program Files\InstaBox\InstaBoxControlCenter.exe`
	got := RunCommand(path, true)
	if !strings.HasSuffix(got, `" --tray`) {
		t.Fatalf("expected tray argument, got %q", got)
	}
	enabled, minimized := MatchCommand(got, path)
	if !enabled || !minimized {
		t.Fatalf("command did not round-trip: enabled=%v minimized=%v", enabled, minimized)
	}
}

func TestMatchCommandRejectsDifferentExecutable(t *testing.T) {
	got := RunCommand(`C:\Program Files\InstaBox\InstaBoxControlCenter.exe`, false)
	if enabled, _ := MatchCommand(got, `D:\Other\InstaBoxControlCenter.exe`); enabled {
		t.Fatal("different executable path must not be considered enabled")
	}
}
