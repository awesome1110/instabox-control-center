package sshdiag

import (
	"strings"
	"testing"
)

func TestParseSSHConfigOutput(t *testing.T) {
	v := parseSSHConfigOutput("hostname ssh.instabox.sh\nuser m_123\nport 22\nidentityfile C:/Users/test/.ssh/id_ed25519\ncertificatefile C:/Users/test/.ssh/id_ed25519-cert.pub\n")
	if first(v, "hostname") != "ssh.instabox.sh" || first(v, "user") != "m_123" || first(v, "port") != "22" {
		t.Fatalf("bad parse: %#v", v)
	}
	if first(v, "identityfile") == "" || first(v, "certificatefile") == "" {
		t.Fatalf("missing SSH paths: %#v", v)
	}
}
func TestExpandPath(t *testing.T) {
	if expandPath("none") != "" {
		t.Fatal("none should be empty")
	}
	if expandPath("$HOME/.ssh/key") == "$HOME/.ssh/key" {
		t.Fatal("environment variable not expanded")
	}
}

func TestParseCertificateExpiry(t *testing.T) {
	value, ok := parseCertificateExpiry("Type: ssh-ed25519-cert-v01@openssh.com\nValid: from 2026-12-12T00:00:00 to 2026-12-14T00:00:00\n")
	if !ok || value.Year() != 2026 || value.Day() != 14 {
		t.Fatalf("could not parse certificate expiry: %v %v", value, ok)
	}
	if _, ok := parseCertificateExpiry("Valid: forever"); ok {
		t.Fatal("invalid validity range accepted")
	}
}

func TestConnectionRequiresAliasAndConfig(t *testing.T) {
	if result := TestConnection(nil, "", ""); result.Success || result.Message == "" {
		t.Fatalf("empty alias should fail clearly: %#v", result)
	}
	if result := TestConnection(nil, "bad alias", ""); result.Success || result.Message == "" {
		t.Fatalf("invalid alias should fail clearly: %#v", result)
	}
	if result := TestConnection(nil, "valid-alias", ""); result.Success || result.Message == "" {
		t.Fatalf("missing config should fail clearly: %#v", result)
	}
}

func TestSanitizeConnectionOutput(t *testing.T) {
	if got := sanitizeConnectionOutput("  line one\r\nline two  "); got != "line one line two" {
		t.Fatalf("unexpected sanitized output: %q", got)
	}
	long := strings.Repeat("x", 500)
	if got := sanitizeConnectionOutput(long); len(got) != 360 || !strings.HasSuffix(got, "...") {
		t.Fatalf("output should be bounded to 360 bytes, got %d", len(got))
	}
}
