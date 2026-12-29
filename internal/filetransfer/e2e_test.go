package filetransfer

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestMain lets the test binary stand in for ssh: it runs the remote command
// locally with sh, so the real tar/cat pipelines are exercised end to end.
func TestMain(m *testing.M) {
	if os.Getenv("FAKE_SSH") == "1" {
		args := os.Args[1:]
		cmd := exec.Command("sh", "-c", args[len(args)-1])
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				os.Exit(ee.ExitCode())
			}
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func fakeClient(t *testing.T) (Client, string) {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	if _, err := exec.LookPath("tar"); err != nil {
		t.Skip("no tar")
	}
	home := t.TempDir()
	t.Setenv("FAKE_SSH", "1")
	t.Setenv("HOME", home)
	exe, _ := os.Executable()
	return Client{Alias: "box", ConfigPath: filepath.Join(home, "cfg"), SSHPath: exe}, home
}

func write(t *testing.T, p, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFileAndFolderRoundTrip(t *testing.T) {
	c, home := fakeClient(t)
	src := t.TempDir()
	write(t, filepath.Join(src, "proj dir", "a.txt"), "alpha")
	write(t, filepath.Join(src, "proj dir", "sub", "b it's.txt"), "beta")
	write(t, filepath.Join(src, "single.txt"), "one")
	ctx := context.Background()

	if err := c.UploadFile(ctx, "~/Up loads", filepath.Join(src, "single.txt")); err != nil {
		t.Fatal(err)
	}
	if err := c.UploadFile(ctx, "~/Up loads", filepath.Join(src, "proj dir")); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(home, "Up loads", "single.txt")); string(b) != "one" {
		t.Fatalf("file upload: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(home, "Up loads", "proj dir", "sub", "b it's.txt")); string(b) != "beta" {
		t.Fatalf("folder upload: %q", b)
	}

	dl := t.TempDir()
	got, err := c.DownloadToDir(ctx, "~/Up loads/proj dir", dl)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(got) != "proj dir" {
		t.Fatalf("saved as %s", got)
	}
	if b, _ := os.ReadFile(filepath.Join(got, "a.txt")); string(b) != "alpha" {
		t.Fatalf("folder download: %q", b)
	}
	// A second download must not overwrite the first.
	got2, err := c.DownloadToDir(ctx, "~/Up loads/proj dir", dl)
	if err != nil || got2 == got {
		t.Fatalf("second download: %v %s", err, got2)
	}
	f, err := c.DownloadToDir(ctx, "~/Up loads/single.txt", dl)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(f); string(b) != "one" {
		t.Fatalf("file download: %q", b)
	}
	if entries, _ := os.ReadDir(dl); len(entries) != 3 {
		t.Fatalf("scratch folders left behind: %v", entries)
	}
	if _, err = c.DownloadToDir(ctx, "~/missing", dl); err == nil {
		t.Fatal("missing path should fail")
	}
}

func TestSplitRemote(t *testing.T) {
	if p, b, err := splitRemote("~/a/b/"); err != nil || p != "~/a" || b != "b" {
		t.Fatal(p, b, err)
	}
	if _, _, err := splitRemote("~"); err == nil {
		t.Fatal("home itself should be rejected")
	}
}
