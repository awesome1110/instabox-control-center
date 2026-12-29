package diagnostics

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"instabox.local/controlcenter/internal/core"
)

func TestRedactSecrets(t *testing.T) {
	in := "Authorization: Bearer abcdef API_KEY=secret123\n-----BEGIN OPENSSH PRIVATE KEY-----\nsecret\n-----END OPENSSH PRIVATE KEY----- https://host/path?token=secret"
	out := Redact(in)
	for _, forbidden := range []string{"abcdef", "secret123", "-----BEGIN OPENSSH", "?token=secret"} {
		if strings.Contains(out, forbidden) {
			t.Fatalf("secret not redacted: %q in %q", forbidden, out)
		}
	}
}

func TestBuildDiagnosticsDoesNotContainCredentialsOrRawMachineIDs(t *testing.T) {
	now := time.Now().UTC()
	s := core.State{
		Accounts:   []core.Account{{ID: "account-secret-id", Name: "Production", Health: "Connected", Enabled: true}},
		Machines:   []core.Machine{{ID: "account-secret-id/machine-secret", Account: "account-secret-id", Name: "db-prod", State: "RUNNING", SSHAlias: "prod-db", Seen: now}},
		Operations: []core.Operation{{ID: "op-1", AccountID: "account-secret-id", MachineID: "account-secret-id/machine-secret", Action: "Pause", State: "FAILED", Error: "API_KEY=secret-value"}},
		Events:     []core.Event{{At: now, Machine: "db-prod", Action: "API request", Result: "Bearer supersecret"}},
	}
	b, err := Build(s, now, "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	for _, forbidden := range []string{"account-secret-id", "machine-secret", "secret-value", "supersecret"} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("diagnostic leaked %q: %s", forbidden, text)
		}
	}
	var parsed Bundle
	if err := json.Unmarshal(b, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed.Counts.Accounts != 1 || parsed.Counts.Machines != 1 || parsed.Counts.Operations != 1 {
		t.Fatalf("bad counts: %+v", parsed.Counts)
	}
}

func TestRedactModernTokensEmailsAndCredentialURLs(t *testing.T) {
	input := strings.Join([]string{
		"contact admin@example.com",
		"github=ghp_abcdefghijklmnopqrstuvwxyz1234567890",
		"SLACK_TEST_TOKEN_PLACEHOLDER",
		"jwt=eyJabcdefghijk.abcdefghijk.abcdefghijk",
		"aws=AKIA1234567890ABCDEF",
		"url=https://operator:secret@host.example/path?token=secret",
		"secret=\"quoted value\"",
	}, " ")
	out := Redact(input)
	for _, forbidden := range []string{"admin@example.com", "ghp_abcdefghijklmnopqrstuvwxyz", "xoxb-1234567890", "eyJabcdefghijk", "AKIA1234567890ABCDEF", "operator:secret", "?token=secret", "quoted value"} {
		if strings.Contains(out, forbidden) {
			t.Fatalf("sensitive value was not redacted: %q in %q", forbidden, out)
		}
	}
}

func TestBuildFingerprintsWorkspaceMachineAndOperationIdentifiers(t *testing.T) {
	now := time.Now().UTC()
	s := core.State{
		Accounts:   []core.Account{{ID: "workspace-internal-id", Name: "operator@example.com", Health: "Connected"}},
		Machines:   []core.Machine{{ID: "workspace-internal-id/machine-private-id", Account: "workspace-internal-id", Name: "private-hostname", State: "RUNNING"}},
		Operations: []core.Operation{{ID: "local-operation-secret-id", AccountID: "workspace-internal-id", MachineID: "workspace-internal-id/machine-private-id", ProviderID: "provider-operation-private-id", State: "SUCCEEDED"}},
		Events:     []core.Event{{At: now, Machine: "private-hostname", Action: "Resume", Result: "completed for operator@example.com"}},
	}
	b, err := Build(s, now, "1.7.0")
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	for _, forbidden := range []string{"operator@example.com", "private-hostname", "workspace-internal-id", "machine-private-id", "local-operation-secret-id", "provider-operation-private-id"} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("diagnostic leaked %q: %s", forbidden, text)
		}
	}
	if !strings.Contains(text, "instabox-control-center-diagnostics-v2") {
		t.Fatalf("unexpected format version: %s", text)
	}
}
