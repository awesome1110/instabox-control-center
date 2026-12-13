package sshconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManagedBlockPreservesExistingConfigAndReplacesIt(t *testing.T) {
	p := filepath.Join(t.TempDir(), ".ssh", "config")
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("Host github.com\n  User git\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := UpsertManaged(p, "myvps1", "Host myvps1\n  HostName ssh.instabox.sh\n  User m_1"); err != nil {
		t.Fatal(err)
	}
	if err := UpsertManaged(p, "myvps1", "Host myvps1\n  HostName ssh.instabox.sh\n  User m_2"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	if !strings.Contains(text, "Host github.com") || !strings.Contains(text, "User m_2") || strings.Contains(text, "User m_1") || strings.Count(text, "BEGIN INSTABOX") != 1 {
		t.Fatalf("bad config: %s", text)
	}
}

func TestManagedAliasInsertedBeforeWildcardDefaults(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(p, []byte("Host *\n  ServerAliveInterval 30\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := UpsertManaged(p, "myvps1", "Host myvps1\n  HostName ssh.instabox.sh\n  User m_1"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	if strings.Index(text, "Host myvps1") < 0 || strings.Index(text, "Host myvps1") > strings.Index(text, "Host *") {
		t.Fatalf("specific alias must precede generic Host * settings: %s", text)
	}
}

func TestDoesNotOverwriteUnmanagedAlias(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config")
	_ = os.WriteFile(p, []byte("Host myvps1\n  HostName example.com\n"), 0600)
	err := UpsertManaged(p, "myvps1", "Host myvps1\n HostName ssh.instabox.sh\n User m_1")
	if err == nil {
		t.Fatal("expected alias collision")
	}
}

func TestRejectsInvalidAliases(t *testing.T) {
	for _, a := range []string{"", "*", "my vps", "../bad", "-bad"} {
		if ValidateAlias(a) == nil {
			t.Fatalf("accepted invalid alias %q", a)
		}
	}
}

func TestRemoveManagedBlock(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config")
	if err := UpsertManaged(p, "myvps1", "Host myvps1\n HostName ssh.instabox.sh\n User m_1"); err != nil {
		t.Fatal(err)
	}
	if err := RemoveManaged(p, "myvps1"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("expected empty config to be removed, got %v", err)
	}
}

func TestHostBlockFromConnectionAndHostCATrust(t *testing.T) {
	block, err := HostBlockFromConnection("myvps1", "api.instabox.sh", 2222, "m_test", `C:\Users\me\.ssh\key.ed25519`, `C:\Users\me\.ssh\key.ed25519-cert.pub`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(block, "HostName api.instabox.sh") || !strings.Contains(block, "Port 2222") || !strings.Contains(block, "CertificateFile") || !strings.Contains(block, "HostKeyAlias api.instabox.sh") || !strings.Contains(block, "StrictHostKeyChecking yes") {
		t.Fatalf("bad block: %s", block)
	}
	p := filepath.Join(t.TempDir(), "known_hosts")
	if err := os.WriteFile(p, []byte("github.com ssh-ed25519 AAAAGITHUB\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := UpsertHostCA(p, "myvps1", []string{"api.instabox.sh"}, "ssh-ed25519 AAAACA comment"); err != nil {
		t.Fatal(err)
	}
	if err := UpsertHostCA(p, "myvps1", []string{"api.instabox.sh"}, "ssh-ed25519 AAAANEW comment"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	if !strings.Contains(text, "github.com ssh-ed25519 AAAAGITHUB") || !strings.Contains(text, "AAAANEW") || strings.Contains(text, "AAAACA") || strings.Count(text, "BEGIN INSTABOX CONTROL CENTER HOST CA") != 1 {
		t.Fatalf("bad known_hosts: %s", text)
	}
	if err := RemoveHostCA(p, "myvps1"); err != nil {
		t.Fatal(err)
	}
	b, err = os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "INSTABOX CONTROL CENTER HOST CA") || !strings.Contains(string(b), "github.com") {
		t.Fatalf("host CA removal damaged user entries: %s", b)
	}
}
